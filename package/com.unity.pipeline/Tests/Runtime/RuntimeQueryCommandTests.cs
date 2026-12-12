using Newtonsoft.Json.Linq;
using NUnit.Framework;
using Unity.Pipeline.Runtime.Commands;
using UnityEngine;

namespace Unity.Pipeline.Tests.Runtime
{
    public class RuntimeQueryCommandTests
    {
        GameObject root;
        GameObject first;
        GameObject second;

        [SetUp]
        public void CreateSiblings()
        {
            root = new GameObject("QueryTestRoot");
            first = new GameObject("Same");
            second = new GameObject("Same");
            first.transform.SetParent(root.transform);
            second.transform.SetParent(root.transform);
        }

        [TearDown]
        public void Cleanup() => Object.DestroyImmediate(root);

        [Test]
        public void SamePath_RetainsEachIdentityAcrossPages()
        {
            JObject Page(int offset) => JObject.FromObject(RuntimeQueryCommand.Query(
                path: "QueryTestRoot/Same", parentId: root.GetInstanceID(), limit: 1, offset: offset).Value);

            var a = Page(0);
            var b = Page(1);
            Assert.AreEqual(2, (int)a["matched"]);
            Assert.IsTrue((bool)a["hasMore"]);
            Assert.IsFalse((bool)b["hasMore"]);
            CollectionAssert.AreEquivalent(new[] { first.GetInstanceID(), second.GetInstanceID() },
                new[] { (int)a["nodes"][0]["instanceId"], (int)b["nodes"][0]["instanceId"] });
            Assert.IsEmpty((JArray)Page(2)["nodes"]);
        }

        [Test]
        public void InactiveParent_DoesNotChangeChildState()
        {
            root.SetActive(false);
            var snapshot = JObject.FromObject(RuntimeQueryCommand.Query(
                instanceId: first.GetInstanceID(), component: "UnityEngine.Transform").Value);
            Assert.AreEqual(1, (int)snapshot["matched"]);
            Assert.IsTrue((bool)snapshot["nodes"][0]["activeSelf"]);
            Assert.IsFalse((bool)snapshot["nodes"][0]["activeInHierarchy"]);
            var active = JObject.FromObject(RuntimeQueryCommand.Query(
                parentId: root.GetInstanceID(), includeInactive: false).Value);
            Assert.AreEqual(0, (int)active["matched"]);
            Assert.IsTrue(first.activeSelf);
            Assert.IsFalse(root.activeSelf);
        }

        [TestCase(-1, 10)]
        [TestCase(0, 0)]
        [TestCase(0, 201)]
        public void InvalidPage_Fails(int offset, int limit)
        {
            Assert.IsFalse(RuntimeQueryCommand.Query(offset: offset, limit: limit).Success);
        }
    }
}
