using Newtonsoft.Json.Linq;
using NUnit.Framework;
using System.Linq;
using Unity.Pipeline.Commands;
using Unity.Pipeline.Runtime.Commands;
using UnityEngine;

namespace Unity.Pipeline.Tests.Runtime
{
    public class CommandFailureTests
    {
        [Test]
        public void StructuredValidationDoesNotPromiseArgvDiagnostics()
        {
            var response = Models.CommandExecutionResponse.CmdFailure("qa", "Parameter Validation Failed",
                "Missing argument", Models.CommandExecutionResponse.ValidationFailed);
            var json = JObject.FromObject(response);
            Assert.AreEqual("PARAMETER_VALIDATION_FAILED", (string)json["errorCode"]);
            Assert.AreEqual("Missing argument", (string)json["errorDetails"]);
            Assert.IsNull(json["argProblems"]);
            Assert.IsNull(json["commandSchema"]);
            Assert.IsNull(Models.CommandExecutionResponse.CmdFailure("qa", "failure", "detail").ErrorCode);
        }
    }

    public class InputDiscoveryTests
    {
        enum Stage { Idle = 0, Running = 10 }
        [System.Flags] enum Access : ulong { Read = 1, Write = 4, High = 1UL << 63 }

        static int Read([CliArg("stage", "Stage", Required = true)] Stage stage,
            Access access = Access.Read) => (int)stage;

        [Test]
        public void RequiredEnumDistinguishesOmissionFromExplicitZero()
        {
            using (CommandRegistry.RegisterCommand("qa_required", "Required", (System.Func<Stage, Access, int>)Read))
            {
                var command = CommandRegistry.DiscoverCommands().Single(c => c.Name == "qa_required");
                var missing = BasePipelineServer.ExtractCommandParameters(command, new JObject(), out var error);
                Assert.IsNull(error);
                Assert.IsNull(missing[0]);
                Assert.AreEqual(Access.Read, missing[1]);
                var supplied = BasePipelineServer.ExtractCommandParameters(command, new JObject { ["stage"] = 0 }, out error);
                Assert.IsNull(error);
                Assert.AreEqual(Stage.Idle, supplied[0]);
            }
        }

        [Test]
        public void EnumSchemaPreservesNamesAndUnderlyingValues()
        {
            using (CommandRegistry.RegisterCommand("qa_schema", "Schema", (System.Func<Stage, Access, int>)Read))
            {
                var command = CommandRegistry.DiscoverCommands().Single(c => c.Name == "qa_schema");
                var schema = JObject.Parse(JsonSchemaGenerator.GenerateCommandSchema(command));
                CollectionAssert.AreEqual(new[] { "stage" }, schema["required"].Values<string>());
                var stage = schema["properties"]["stage"];
                Assert.AreEqual("Running", (string)stage["enum"][1]);
                Assert.AreEqual("10", (string)stage["x-unity-enum"]["members"][1]["value"]);
                var access = schema["properties"]["access"]["x-unity-enum"];
                Assert.IsTrue((bool)access["flags"]);
                Assert.AreEqual("value", (string)access["numericMode"]);
                Assert.AreEqual("9223372036854775808", (string)access["members"][2]["value"]);
            }
        }
    }

    public class CommandEffectTests
    {
        [Test]
        public void BuiltInCommandsDeclareEffects()
        {
            var commands = CommandRegistry.DiscoverCommands()
                .Where(c => !c.IsDynamic && (c.Package == "Unity.Pipeline" || c.Package == "Unity.Pipeline.Editor"))
                .ToDictionary(c => c.Name);
            CollectionAssert.IsEmpty(commands.Values.Where(c => c.Effect == CommandEffect.Unknown)
                .Select(c => c.Name).ToArray());
            Assert.AreEqual(CommandEffect.ReadOnly, commands["runtime_query"].Effect);
            Assert.AreEqual(CommandEffect.Stateful, commands["runtime_interact"].Effect);
            Assert.AreEqual(CommandEffect.Destructive, commands["eval"].Effect);
#if UNITY_EDITOR
            Assert.AreEqual(CommandEffect.Destructive, commands["menu"].Effect);
            Assert.AreEqual(CommandEffect.Destructive, commands["batch"].Effect);
            Assert.AreEqual(CommandEffect.Destructive, commands["profiler_analyze"].Effect);
#endif
        }

        [Test]
        public void NoEffectDeclarationStaysUnknown()
        {
            using (CommandRegistry.RegisterCommand("qa_undeclared_effect", "Effect test", (System.Func<int>)Read))
            {
                var command = CommandRegistry.DiscoverCommands().Single(c => c.Name == "qa_undeclared_effect");
                Assert.AreEqual(CommandEffect.Unknown, command.Effect);
            }
        }

        static int Read() => 1;
    }

    // Build this test assembly without a dependency on the optional URP package.
    public class RuntimeCaptureStackTests
    {
        Camera root;
        Camera overlay;
        System.Type dataType;
        System.Reflection.MethodInfo resolve;

        [SetUp]
        public void CreateCameras()
        {
            dataType = System.Type.GetType("UnityEngine.Rendering.Universal.UniversalAdditionalCameraData, Unity.RenderPipelines.Universal.Runtime");
            var pipeline = UnityEngine.Rendering.GraphicsSettings.currentRenderPipeline;
            if (dataType == null || !pipeline || pipeline.GetType().FullName != "UnityEngine.Rendering.Universal.UniversalRenderPipelineAsset")
                Assert.Ignore("Requires an active URP project.");
            resolve = typeof(RuntimeScreenshotCommand).GetMethod("ResolveStack",
                System.Reflection.BindingFlags.NonPublic | System.Reflection.BindingFlags.Static);
            Assert.IsNotNull(resolve);
            root = new GameObject("Base").AddComponent<Camera>();
            overlay = new GameObject("Overlay").AddComponent<Camera>();
        }

        [TearDown]
        public void DestroyCameras()
        {
            if (root) Object.DestroyImmediate(root.gameObject);
            if (overlay) Object.DestroyImmediate(overlay.gameObject);
        }

        void ConfigureOverlay(bool attach)
        {
            var role = dataType.GetProperty("renderType");
            role.SetValue(overlay.gameObject.AddComponent(dataType), System.Enum.Parse(role.PropertyType, "Overlay"));
            if (attach)
            {
                var data = root.gameObject.AddComponent(dataType);
                var stack = (System.Collections.Generic.List<Camera>)dataType.GetProperty("cameraStack").GetValue(data);
                Assert.IsNotNull(stack, "The test renderer must support camera stacking.");
                stack.Add(overlay);
            }
        }

        [Test]
        public void CameraWithoutAdditionalDataIsAnImplicitBase()
        {
            var args = new object[] { new[] { root }, null };
            Assert.AreSame(root, resolve.Invoke(null, args));
            Assert.AreSame(root, args[1]);
        }

        [Test]
        public void UIRendersOnLastActiveCameraEvenWhenEnumerationIsReversed()
        {
            ConfigureOverlay(true);
            var args = new object[] { new[] { overlay, root }, null };
            Assert.AreSame(root, resolve.Invoke(null, args));
            Assert.AreSame(overlay, args[1]);
            overlay.enabled = false;
            args[0] = new[] { root };
            Assert.AreSame(root, resolve.Invoke(null, args));
            Assert.AreSame(root, args[1]);
        }

        [TestCase(false, "exactly one")]
        [TestCase(true, "outside")]
        public void RejectsSecondBaseOrUnownedOverlay(bool makeOverlay, string reason)
        {
            if (makeOverlay) ConfigureOverlay(false);
            var error = Assert.Throws<System.Reflection.TargetInvocationException>(() =>
                resolve.Invoke(null, new object[] { new[] { root, overlay }, null }));
            Assert.IsInstanceOf<System.InvalidOperationException>(error.InnerException);
            StringAssert.Contains(reason, error.InnerException.Message);
        }
    }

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
        public void SceneOnly_ReturnsActiveSceneWithoutEnumeratingNodes()
        {
            var result = JObject.FromObject(RuntimeQueryCommand.Query(sceneOnly: true).Value);
            var current = UnityEngine.SceneManagement.SceneManager.GetActiveScene();
            Assert.AreEqual(current.handle, (int)result["activeScene"]["handle"]);
            Assert.AreEqual(current.name, (string)result["activeScene"]["name"]);
            Assert.AreEqual(current.path, (string)result["activeScene"]["path"]);
            Assert.IsTrue((bool)result["activeScene"]["isLoaded"]);
            Assert.IsNull(result["nodes"]);
        }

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

        [Test]
        public void Interaction_RejectsAmbiguousMismatchedAndInactiveNodesBeforeInput()
        {
            void Check(string reason, int id, string path)
            {
                var task = RuntimeInteractCommand.Interact("click", id, path);
                Assert.IsTrue(task.IsCompleted, "Selection failures must precede input dispatch.");
                Assert.IsFalse(task.Result.Success);
                var error = JObject.FromObject(task.Result.Value);
                Assert.IsFalse((bool)error["injected"]);
                if ((string)error["reason"] == "unavailable")
                    Assert.Ignore("Requires uGUI with active Input System.");
                Assert.AreEqual(reason, (string)error["reason"]);
            }
            Check("missing_target", 0, null);
            Check("ambiguous", 0, "QueryTestRoot/Same");
            Check("not_found", first.GetInstanceID(), "QueryTestRoot/Other");
            Check("unsupported", second.GetInstanceID(), null);
            root.SetActive(false);
            Check("inactive", first.GetInstanceID(), "QueryTestRoot/Same");
        }
    }
}
