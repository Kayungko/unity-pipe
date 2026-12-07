#if UNITY_EDITOR
using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Text;
using System.Text.RegularExpressions;

namespace Unity.Pipeline.Editor.Commands.Assets
{
    // Unity stores short GUID-based tar member names. The actual project paths
    // are UTF-8 text in pathname members, independent of the tar name encoding.
    static class UnityPackageArchive
    {
        const int BlockSize = 512;
        static readonly UTF8Encoding Utf8 = new UTF8Encoding(false, true);
        static readonly Regex MetaGuid = new Regex(@"(?m)^guid:[ \t]*([0-9a-fA-F]{32})[ \t]*\r?$");
        delegate long VisitMember(Stream stream, string guid, string member, long length, long modifiedTime);

        internal sealed class Entry
        {
            public string Guid;
            public string Path;
            public bool HasAsset;
            public bool HasMeta;
            public string MetaAssetGuid;
        }

        internal static Entry[] Read(Stream input)
        {
            var entries = new Dictionary<string, Entry>(StringComparer.Ordinal);
            Visit(input, (stream, guid, member, length, _) =>
            {
                if (!entries.TryGetValue(guid, out var entry))
                    entries.Add(guid, entry = new Entry { Guid = guid });
                switch (member)
                {
                    case "pathname":
                        if (entry.Path != null)
                            throw new InvalidDataException("Duplicate pathname for GUID " + guid);
                        entry.Path = ReadText(stream, length, 32 * 1024).TrimEnd('\r', '\n');
                        return length;
                    case "asset.meta":
                        if (entry.HasMeta)
                            throw new InvalidDataException("Duplicate metadata for GUID " + guid);
                        entry.HasMeta = true;
                        // Unity writes the GUID in the metadata header. Importer
                        // settings below it can be large and need no text decoding.
                        var prefix = new byte[(int)Math.Min(length, 4096)];
                        ReadExact(stream, prefix, prefix.Length);
                        var match = MetaGuid.Match(Encoding.UTF8.GetString(prefix).TrimStart('\uFEFF'));
                        entry.MetaAssetGuid = match.Success ? match.Groups[1].Value.ToLowerInvariant() : null;
                        return prefix.Length;
                    default:
                        if (entry.HasAsset)
                            throw new InvalidDataException("Duplicate asset payload for GUID " + guid);
                        entry.HasAsset = true;
                        return 0;
                }
            });
            if (entries.Count == 0)
                throw new InvalidDataException("The archive contains no Unity assets");
            return entries.Values.OrderBy(entry => entry.Path, StringComparer.Ordinal).ThenBy(entry => entry.Guid).ToArray();
        }

        internal static void WriteAssets(Stream input, string output, Dictionary<string, string> selected)
        {
            using var file = File.Open(output, FileMode.CreateNew);
            using var gzip = new GZipStream(file, CompressionMode.Compress);
            var directories = new HashSet<string>();
            var buffer = new byte[64 * 1024];
            Visit(input, (stream, guid, member, length, modifiedTime) =>
            {
                if (!selected.TryGetValue(guid, out var validatedPath))
                    return 0;
                if (directories.Add(guid))
                    WriteHeader(gzip, guid + "/", 0, (byte)'5', modifiedTime);
                if (member == "pathname")
                {
                    var path = Utf8.GetBytes(validatedPath);
                    WriteHeader(gzip, guid + "/pathname", path.Length, (byte)'0', modifiedTime);
                    gzip.Write(path, 0, path.Length);
                    WritePadding(gzip, buffer, path.Length);
                    return 0;
                }
                WriteHeader(gzip, guid + "/" + member, length, (byte)'0', modifiedTime);
                Transfer(stream, gzip, buffer, length);
                WritePadding(gzip, buffer, length);
                return length;
            });
            Array.Clear(buffer, 0, 2 * BlockSize);
            gzip.Write(buffer, 0, 2 * BlockSize);
        }

        // Visitors report bytes consumed, and Visit skips the remaining data.
        static void Visit(Stream input, VisitMember visitor)
        {
            input.Position = 0;
            using var gzip = new GZipStream(input, CompressionMode.Decompress, leaveOpen: true);
            var header = new byte[BlockSize];
            var buffer = new byte[64 * 1024];
            while (true)
            {
                ReadExact(gzip, header, BlockSize);
                if (header.All(value => value == 0))
                {
                    ReadExact(gzip, header, BlockSize);
                    if (header.Any(value => value != 0))
                        throw new InvalidDataException("Invalid tar end marker");
                    int count;
                    while ((count = gzip.Read(buffer, 0, buffer.Length)) != 0)
                        for (var i = 0; i < count; i++)
                            if (buffer[i] != 0)
                                throw new InvalidDataException("Unexpected data after the tar end marker");
                    return;
                }
                if (ReadOctal(header, 148, 8) != Checksum(header))
                    throw new InvalidDataException("Invalid tar header checksum");
                var type = header[156];
                if (type != 0 && type != '0' && type != '5')
                    throw new InvalidDataException("Unsupported tar entry type in .unitypackage");
                var size = ReadOctal(header, 124, 12);
                var name = ReadField(header, 0, 100);
                var prefix = ReadField(header, 345, 155);
                if (prefix.Length != 0)
                    name = prefix + "/" + name;
                if (name.StartsWith("./", StringComparison.Ordinal))
                    name = name.Substring(2);
                var slash = name.IndexOf('/');
                var member = slash < 0 ? "" : name.Substring(slash + 1);
                var core = member == "pathname" || member == "asset.meta" || member == "asset";
                long consumed = 0;
                if (core)
                {
                    var guid = name.Substring(0, slash).ToLowerInvariant();
                    if (type == '5' || guid.Length != 32 || !Guid.TryParseExact(guid, "N", out _))
                        throw new InvalidDataException("Invalid core tar entry: " + name);
                    consumed = visitor(gzip, guid, member, size, ReadOctal(header, 136, 12));
                }
                Transfer(gzip, null, buffer, size - consumed + Padding(size));
            }
        }

        static void WriteHeader(Stream output, string name, long size, byte type, long modifiedTime)
        {
            var header = new byte[BlockSize];
            Encoding.ASCII.GetBytes(name).CopyTo(header, 0);
            WriteOctal(header, 100, 8, type == '5' ? 493 : 420);
            WriteOctal(header, 108, 8, 0);
            WriteOctal(header, 116, 8, 0);
            WriteOctal(header, 124, 12, size);
            WriteOctal(header, 136, 12, modifiedTime);
            header[156] = type;
            Encoding.ASCII.GetBytes("ustar\0" + "00").CopyTo(header, 257);
            WriteOctal(header, 148, 7, Checksum(header));
            header[155] = (byte)' ';
            output.Write(header, 0, header.Length);
        }

        static int Checksum(byte[] header)
        {
            var sum = 0;
            for (var i = 0; i < header.Length; i++)
                sum += i >= 148 && i < 156 ? 32 : header[i];
            return sum;
        }

        static long ReadOctal(byte[] header, int offset, int count)
        {
            var field = ReadField(header, offset, count).Trim();
            if (field.Length == 0 || field.Any(value => value < '0' || value > '7'))
                throw new InvalidDataException("Invalid tar number");
            return Convert.ToInt64(field, 8);
        }

        static void WriteOctal(byte[] header, int offset, int count, long value)
        {
            var octal = Convert.ToString(value, 8);
            if (octal.Length >= count)
                throw new InvalidDataException("Asset is too large for the Unity package format");
            Encoding.ASCII.GetBytes(octal.PadLeft(count - 1, '0')).CopyTo(header, offset);
        }

        static string ReadText(Stream stream, long size, int limit)
        {
            if (size <= 0 || size > limit)
                throw new InvalidDataException("Unity package metadata has an unexpected size");
            var bytes = new byte[(int)size];
            ReadExact(stream, bytes, bytes.Length);
            return Utf8.GetString(bytes).TrimStart('\uFEFF');
        }

        static string ReadField(byte[] header, int offset, int count)
        {
            var end = Array.IndexOf(header, (byte)0, offset, count);
            return Encoding.ASCII.GetString(header, offset, end < 0 ? count : end - offset);
        }

        static int Padding(long size) => (int)((BlockSize - size % BlockSize) % BlockSize);

        static void WritePadding(Stream output, byte[] buffer, long size)
        {
            var padding = Padding(size);
            Array.Clear(buffer, 0, padding);
            output.Write(buffer, 0, padding);
        }

        static void ReadExact(Stream stream, byte[] buffer, int count)
        {
            for (var offset = 0; offset < count;)
            {
                var received = stream.Read(buffer, offset, count - offset);
                if (received == 0)
                    throw new EndOfStreamException("Incomplete Unity package");
                offset += received;
            }
        }

        static void Transfer(Stream input, Stream output, byte[] buffer, long count)
        {
            while (count > 0)
            {
                var length = (int)Math.Min(count, buffer.Length);
                ReadExact(input, buffer, length);
                output?.Write(buffer, 0, length);
                count -= length;
            }
        }
    }
}
#endif
