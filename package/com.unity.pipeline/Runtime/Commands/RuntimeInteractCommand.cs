#if PIPELINE_UGUI && ENABLE_INPUT_SYSTEM && PIPELINE_INPUT_SYSTEM
#define PIPELINE_CAN_INTERACT
#endif
using System.Collections.Generic;
using System.Threading.Tasks;
using Unity.Pipeline.Commands;
using UnityEngine;
#if PIPELINE_UGUI
using UnityEngine.UI;
#endif
#if PIPELINE_CAN_INTERACT
using UnityEngine.EventSystems;
using UnityEngine.InputSystem;
using UnityEngine.InputSystem.UI;
#endif

namespace Unity.Pipeline.Runtime.Commands
{
    static class RuntimeInteractCommand
    {
        internal static object State(Component part)
        {
#if PIPELINE_UGUI
            if (part is Selectable control)
            {
                bool interactable = control.isActiveAndEnabled && control.IsInteractable();
                if (control is Toggle toggle)
                    return new { interactable, toggle.isOn };
                if (control is Slider slider)
                    return new { interactable, slider.value, slider.normalizedValue, slider.minValue, slider.maxValue, slider.wholeNumbers };
                if (control is InputField field)
                    return new { interactable, field.readOnly, field.isFocused,
                        text = field.inputType == InputField.InputType.Password ? null : field.text };
                if (control is Button)
                    return new { interactable };
            }
#endif
            return null;
        }

        [CliCommand("runtime_interact", "Interact with exactly one live uGUI control and verify its result.",
            MainThreadRequired = true, Effect = CommandEffect.Stateful, Tags = new[] { "runtime/input" })]
        public static Task<PipelineCommandResult> Interact(
            [CliArg("action", "click (Button), toggle (Toggle), slide (Slider) or type (InputField).", Required = true, Choices = new[] { "click", "toggle", "slide", "type" })] string action,
            [CliArg("instanceId", "GameObject ID from runtime_query in this session.")] int instanceId = 0,
            [CliArg("path", "Exact, unique GameObject hierarchy path.")] string path = null,
            [CliArg("normalizedValue", "Slider position in [0,1], before whole-number rounding.")] float normalizedValue = -1,
            [CliArg("text", "Replacement text for a non-password InputField.")] string text = null)
        {
#if PIPELINE_CAN_INTERACT
            return Execute(action, instanceId, path, normalizedValue, text);
#else
            return Task.FromResult(Reject("unavailable", "Requires uGUI and an active Input System package."));
#endif
        }

        static PipelineCommandResult Reject(string reason, string message, int blockerId = 0) =>
            PipelineCommandResult.Fail(message, new { reason, injected = false, blockerId });

#if PIPELINE_CAN_INTERACT
        static bool s_InProgress;

        static async Task<PipelineCommandResult> Execute(string action, int id, string path, float normalized, string text)
        {
            if (!Application.isPlaying)
                return Reject("not_playing", "Enter Play Mode before interacting.");
            if (s_InProgress)
                return Reject("busy", "Another UI interaction is in progress.");
            if (id == 0 && string.IsNullOrEmpty(path))
                return Reject("missing_target", "Specify instanceId or an exact path.");

            GameObject target = null;
            foreach (var go in Object.FindObjectsByType<GameObject>(FindObjectsInactive.Include, FindObjectsSortMode.None))
            {
                if (!go.scene.isLoaded || (id != 0 && go.GetInstanceID() != id) ||
                    (path != null && RuntimeQueryCommand.HierarchyPath(go.transform) != path))
                    continue;
                if (target)
                    return Reject("ambiguous", "Multiple nodes match. Use instanceId from runtime_query.");
                target = go;
            }
            if (!target)
                return Reject("not_found", "No live node matched the supplied selector.");
            if (!target.activeInHierarchy)
                return Reject("inactive", "The node or an ancestor is inactive.");
            var controls = target.GetComponents<Selectable>();
            if (controls.Length != 1)
                return Reject("unsupported", "Expected exactly one uGUI Selectable on the node.");

            var control = controls[0];
            var button = control as Button;
            var toggle = control as Toggle;
            var slider = control as Slider;
            var field = control as InputField;
            if (!(button && action == "click" || toggle && action == "toggle" ||
                  slider && action == "slide" || field && action == "type"))
                return Reject("wrong_action", "Action does not match the target control.");
            if (!control.isActiveAndEnabled || !control.IsInteractable())
                return Reject("not_interactable", "Disabled control or non-interactable CanvasGroup.");
            if (field && (field.readOnly || field.inputType == InputField.InputType.Password ||
                          !field.textComponent || !field.textComponent.font))
                return Reject("not_editable", "Requires a writable non-password InputField with a font.");
            if (field && (text == null || text.Length > 1024 ||
                          (field.characterLimit > 0 && text.Length > field.characterLimit)))
                return Reject("invalid_text", "Supply text within the field limit and 1024 UTF-16 units.");
            if (slider && (!(normalized >= 0 && normalized <= 1) || slider.maxValue <= slider.minValue))
                return Reject("invalid_value", "Supply normalizedValue in [0,1] for a non-empty slider range.");
            if ((!field && text != null) || (!slider && normalized != -1))
                return Reject("unexpected_argument", "Use text only with type and normalizedValue only with slide.");

            var events = EventSystem.current;
            if (!events || !events.isActiveAndEnabled || !(events.currentInputModule is InputSystemUIInputModule module) ||
                !module.isActiveAndEnabled || module.point?.action?.enabled != true || module.leftClick?.action?.enabled != true)
                return Reject("input_module", "Requires an active InputSystemUIInputModule with point and leftClick.");
            var mouse = Mouse.current;
            if (mouse == null || !mouse.enabled || mouse.leftButton.isPressed || Cursor.lockState == CursorLockMode.Locked)
                return Reject("mouse_unavailable", "Requires an enabled, unlocked mouse with the left button up.");

            var canvas = control.GetComponentInParent<Canvas>()?.rootCanvas;
            if (!canvas || !canvas.isActiveAndEnabled || canvas.targetDisplay != 0)
                return Reject("canvas", "Requires an active primary-display canvas.");
            var camera = canvas.renderMode == RenderMode.ScreenSpaceOverlay ? null : canvas.worldCamera;
            if (canvas.renderMode != RenderMode.ScreenSpaceOverlay && (!camera || !camera.isActiveAndEnabled))
                return Reject("camera", "Assign an enabled world camera to this canvas.");

            var rect = (RectTransform)control.transform;
            Vector2 local = rect.rect.center;
            float expected = 0;
            if (slider)
            {
                var graphic = slider.handleRect ? slider.handleRect : slider.fillRect;
                rect = graphic ? graphic.parent as RectTransform : null;
                if (!rect || rect.rect.width <= 0 || rect.rect.height <= 0)
                    return Reject("geometry", "Slider has no usable handle or fill track.");
                var direction = slider.direction;
                bool horizontal = direction == Slider.Direction.LeftToRight || direction == Slider.Direction.RightToLeft;
                bool reverse = direction == Slider.Direction.RightToLeft || direction == Slider.Direction.TopToBottom;
                float t = Mathf.Clamp(reverse ? 1 - normalized : normalized, 0.00001f, 0.99999f);
                local = Rect.NormalizedToPoint(rect.rect, horizontal ? new Vector2(t, .5f) : new Vector2(.5f, t));
                expected = Mathf.Lerp(slider.minValue, slider.maxValue, normalized);
                if (slider.wholeNumbers) expected = Mathf.Round(expected);
            }

            var world = rect.TransformPoint(local);
            var point = RectTransformUtility.WorldToScreenPoint(camera, world);
            if ((camera && camera.WorldToScreenPoint(world).z <= 0) ||
                !(point.x >= 0 && point.x < Screen.width && point.y >= 0 && point.y < Screen.height))
                return Reject("offscreen", "Target point is outside the game view.");
            var blocked = HitTest(events, target, point, slider);
            if (blocked != null) return blocked;

            // Slider.OnPointerDown jumps on the track but only records an offset inside the handle.
            bool drag = slider && slider.handleRect && !Mathf.Approximately(slider.value, expected) &&
                RectTransformUtility.RectangleContainsScreenPoint(slider.handleRect, point, camera);
            var start = point;
            if (drag)
            {
                start = RectTransformUtility.WorldToScreenPoint(camera,
                    slider.handleRect.TransformPoint(slider.handleRect.rect.center));
                blocked = HitTest(events, target, start, true);
                if (blocked != null) return blocked;
            }

            int targetId = target.GetInstanceID();
            int frame = Time.frameCount;
            var before = State(control);
            bool wasOn = toggle && toggle.isOn;
            int clicks = 0;
            void Observe() => clicks++;
            s_InProgress = true;
            try
            {
                if (button) button.onClick.AddListener(Observe);
                var input = RuntimeInputCommand.SimulatePointer(start.x, start.y, drag ? "down" : "click");
                if (!input.Success) return Reject("input_failed", input.Error);
                if (drag)
                {
                    try
                    {
                        await NextUpdate();
                        if (Application.isPlaying && slider && slider.isActiveAndEnabled && slider.IsInteractable() &&
                            events && Mouse.current == mouse && HitTest(events, target, point, true) == null)
                        {
                            RuntimeInputCommand.SimulatePointer(point.x, point.y, "move");
                            await NextUpdate();
                        }
                    }
                    finally
                    {
                        if (Mouse.current == mouse)
                            RuntimeInputCommand.SimulatePointer(point.x, point.y, "up");
                    }
                }
                await NextUpdate();
                bool typed = false;
                if (Application.isPlaying && field && field.isFocused && field.isActiveAndEnabled && field.IsInteractable() &&
                    !field.readOnly && field.inputType != InputField.InputType.Password &&
                    events && events.currentSelectedGameObject == target && HitTest(events, target, point, false) == null)
                {
                    TypeText(field, text);
                    typed = true;
                    await NextUpdate();
                }
                bool verified = action == "click" ? clicks == 1 :
                    toggle ? toggle.isOn != wasOn :
                    slider ? Mathf.Abs(slider.value - expected) <= (slider.maxValue - slider.minValue) * .0001f :
                    typed && field && field.text == text && field.isFocused;
                var result = new
                {
                    action, instanceId = targetId, injected = true, verified, clicks,
                    x = point.x, y = point.y, frameBefore = frame, frameAfter = Time.frameCount,
                    before, after = control ? State(control) : null
                };
                return verified ? PipelineCommandResult.Succeed(result) :
                    PipelineCommandResult.Fail("Input sent but expected state was not observed. Inspect before retrying.", result);
            }
            finally
            {
                if (button) button.onClick.RemoveListener(Observe);
                s_InProgress = false;
            }
        }

        static PipelineCommandResult HitTest(EventSystem events, GameObject target, Vector2 point, bool slider)
        {
            var hits = new List<RaycastResult>();
            events.RaycastAll(new PointerEventData(events) { position = point }, hits);
            var hit = hits.Count > 0 ? hits[0].gameObject : null;
            if (!hit)
                return Reject("no_hit", "No raycast target at the interaction point.");
            if (ExecuteEvents.GetEventHandler<IPointerDownHandler>(hit) != target ||
                (slider ? ExecuteEvents.GetEventHandler<IDragHandler>(hit) != target :
                    ExecuteEvents.GetEventHandler<IPointerClickHandler>(hit) != target))
                return Reject("blocked", "A different node receives pointer events at this point.", hit.GetInstanceID());
            return null;
        }

        static async Task NextUpdate()
        {
            // Player can pump multiple continuations in one frame. Allow EventSystem.Update
            // and InputField.LateUpdate to finish even when dispatch ran after Update.
            int start = Time.frameCount;
            double deadline = Time.realtimeSinceStartupAsDouble + 2;
            while (Application.isPlaying && Time.frameCount - start < 2 &&
                   Time.realtimeSinceStartupAsDouble < deadline)
                await Task.Yield();
        }

        static void TypeText(InputField field, string text)
        {
            // uGUI InputField consumes GUI key events. Preserve built-in validation and change notifications.
            var select = SystemInfo.operatingSystemFamily == OperatingSystemFamily.MacOSX
                ? EventModifiers.Command : EventModifiers.Control;
            var key = new Event { type = EventType.KeyDown, keyCode = KeyCode.A, modifiers = select };
            field.ProcessEvent(key);
            key.modifiers = EventModifiers.None;
            key.keyCode = text.Length == 0 ? KeyCode.Backspace : KeyCode.None;
            if (text.Length == 0) field.ProcessEvent(key);
            foreach (char c in text)
            {
                if (!field || !field.isFocused || !field.isActiveAndEnabled || !field.IsInteractable() || field.readOnly)
                    break;
                key.character = c;
                field.ProcessEvent(key);
            }
            if (field) field.ForceLabelUpdate();
        }
#endif
    }
}
