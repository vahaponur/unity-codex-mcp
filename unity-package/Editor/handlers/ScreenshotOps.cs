using System;
using System.IO;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge.Handlers
{
    public static class ScreenshotOps
    {
        public static object TakeScreenshot(System.Collections.Generic.Dictionary<string, object> parameters)
        {
            string targetName = TryGetString(parameters, "target");
            bool focus = TryGetBool(parameters, "focus", true);

            GameObject target = null;
            if (!string.IsNullOrEmpty(targetName))
                target = GameObject.Find(targetName);

            // ensure scene view
            var sceneView = SceneView.lastActiveSceneView;
            if (sceneView == null && SceneView.sceneViews.Count > 0)
                sceneView = SceneView.sceneViews[0] as SceneView;
            if (sceneView == null)
                throw new Exception("No Scene View is open");

            if (focus && target != null)
            {
                Focus(sceneView, target);
            }

            // capture
            int width = Mathf.FloorToInt(sceneView.position.width);
            int height = Mathf.FloorToInt(sceneView.position.height);

            var rt = RenderTexture.GetTemporary(width, height, 24);
            var prevRT = sceneView.camera.targetTexture;
            var prevActive = RenderTexture.active;
            try
            {
                sceneView.camera.targetTexture = rt;
                sceneView.camera.Render();
                RenderTexture.active = rt;
                var tex = new Texture2D(width, height, TextureFormat.RGB24, false);
                tex.ReadPixels(new Rect(0, 0, width, height), 0, 0);
                tex.Apply();

                string dir = Path.Combine(Application.dataPath, "CodexGenerated", "Screenshots");
                Directory.CreateDirectory(dir);
                var file = Path.Combine(dir, $"screenshot_{DateTime.Now:yyyyMMdd_HHmmss}.png");
                File.WriteAllBytes(file, tex.EncodeToPNG());
                UnityEngine.Object.DestroyImmediate(tex);
                AssetDatabase.Refresh();
                return new
                {
                    path = file,
                    size = new { width, height },
                    target = target != null ? target.name : null,
                    timestamp = DateTime.UtcNow.ToString("o")
                };
            }
            finally
            {
                sceneView.camera.targetTexture = prevRT;
                RenderTexture.active = prevActive;
                RenderTexture.ReleaseTemporary(rt);
            }
        }

        private static void Focus(SceneView sv, GameObject target)
        {
            var renderers = target.GetComponentsInChildren<Renderer>();
            Bounds b;
            if (renderers.Length > 0)
            {
                b = renderers[0].bounds;
                foreach (var r in renderers) b.Encapsulate(r.bounds);
            }
            else
            {
                b = new Bounds(target.transform.position, Vector3.one);
            }
            sv.Frame(b, false);
            float dist = Mathf.Max(b.size.x, b.size.y, b.size.z) * 2.5f;
            var camPos = b.center + new Vector3(dist * 0.7f, dist * 0.5f, -dist * 0.7f);
            sv.pivot = b.center;
            sv.rotation = Quaternion.LookRotation(b.center - camPos);
            sv.size = dist * 0.5f;
            Selection.activeGameObject = target;
            sv.Repaint();
        }

        private static string TryGetString(System.Collections.Generic.Dictionary<string, object> map, string key)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
                return v.ToString();
            return null;
        }
        private static bool TryGetBool(System.Collections.Generic.Dictionary<string, object> map, string key, bool def)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
            {
                if (v is bool b) return b;
                if (bool.TryParse(v.ToString(), out var p)) return p;
            }
            return def;
        }
    }
}

