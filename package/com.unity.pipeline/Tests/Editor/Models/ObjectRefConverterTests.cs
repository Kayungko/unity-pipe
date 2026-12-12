#if UNITY_EDITOR
using System.Linq;
using Unity.Pipeline.Commands;
using NUnit.Framework;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using Unity.Pipeline;
using Unity.Pipeline.Models;

namespace Unity.Pipeline.Tests.Editor.Models
{
    /// <summary>
    /// Tests that <see cref="ObjectRefConverter"/> binds handle-object keys case-INSENSITIVELY
    /// (CLI-220 follow-up). Agents frequently send "instanceID"/"fileID" (capital D); a case-sensitive
    /// lookup dropped those into an empty handle, which then resolved to nothing while the calling
    /// command still reported success.
    /// </summary>
    class ObjectRefConverterTests
    {
        private static ObjectRef Parse(string json) => JsonConvert.DeserializeObject<ObjectRef>(json);

        [Test]
        public void CapitalInstanceID_BindsToInstanceId()
        {
            var r = Parse("{\"instanceID\": 53816}");
            Assert.IsNotNull(r);
            Assert.AreEqual(ObjectId.FromRaw(53816), r.InstanceId, "capital 'instanceID' should bind to InstanceId");
            Assert.IsFalse(r.IsEmpty, "the handle must not be empty");
        }

        [Test]
        public void LowercaseInstanceId_StillBinds()
        {
            Assert.AreEqual(ObjectId.FromRaw(1234), Parse("{\"instanceId\": 1234}").InstanceId);
        }

        [Test]
        public void CapitalFileID_AndGuid_Bind()
        {
            var r = Parse("{\"guid\":\"abc123\",\"fileID\": 99}");
            Assert.AreEqual("abc123", r.Guid);
            Assert.AreEqual(99L, r.FileId, "capital 'fileID' should bind to FileId");
        }

        [Test]
        public void BareInteger_IsInstanceId()
        {
            var r = JToken.Parse("48184").ToObject<ObjectRef>();
            Assert.AreEqual(ObjectId.FromRaw(48184), r.InstanceId);
        }

        class ReferenceList : IStructuredCommandInput
        {
            [JsonProperty("targets")]
            public ObjectRef[] Targets { get; set; }
        }

        static JObject ParameterSchema(System.Type type, bool required = true)
        {
            var method = typeof(ObjectRefConverterTests).GetMethod(nameof(BareInteger_IsInstanceId));
            var parameter = new CommandParameterInfo("target", "Test handle", required, type);
            var command = new CommandInfo("test_ref", "Test", true, method, new[] { parameter });
            var schema = JObject.Parse(JsonSchemaGenerator.GenerateCommandSchema(command));
            return (JObject)schema["properties"]["target"];
        }

        [Test]
        public void ReferenceSchema_DescribesConverterFormsAndOptionalNull()
        {
            var target = ParameterSchema(typeof(ObjectRef));
            Assert.AreEqual("Test handle", (string)target["description"]);
            var forms = (JArray)target["anyOf"];
            Assert.IsNotNull(forms);
            CollectionAssert.AreEquivalent(new[] { "string", "integer", "object" },
                forms.Select(form => (string)form["type"]));
            var structured = forms.Single(form => (string)form["type"] == "object");
            foreach (var name in new[] { "globalId", "path", "guid", "fileId", "instanceId", "hierarchyPath" })
                Assert.IsNotNull(structured["properties"][name], name);

            foreach (var obj in target.DescendantsAndSelf().OfType<JObject>())
            {
                var keys = obj.Properties().Select(property => property.Name).ToArray();
                Assert.AreEqual(keys.Length, keys.Distinct(System.StringComparer.OrdinalIgnoreCase).Count(),
                    "Case-only duplicates cannot be parsed by PowerShell ConvertFrom-Json");
            }

            var optional = ParameterSchema(typeof(ObjectRef), false);
            Assert.IsTrue(optional["anyOf"].Any(form => (string)form["type"] == "null"));
        }

        [Test]
        public void ReferenceSchema_IsAlsoUsedForNestedArrayItems()
        {
            var payload = ParameterSchema(typeof(ReferenceList));
            var items = payload["properties"]["targets"]["items"];
            Assert.IsNotNull(items["anyOf"]);
            Assert.AreEqual("string", (string)ParameterSchema(typeof(string))["type"]);
        }

        [Test]
        public void StringHandles_Path_And_Hierarchy()
        {
            Assert.AreEqual("Assets/Foo.mat", Parse("\"Assets/Foo.mat\"").Path, "Assets/ string is a path");
            Assert.AreEqual("/Player", Parse("\"/Player\"").HierarchyPath, "leading-slash string is a hierarchy path");
        }
    }
}
#endif
