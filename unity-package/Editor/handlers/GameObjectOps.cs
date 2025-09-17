using System;
using System.Collections.Generic;
using System.Linq;
using System.Reflection;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge.Handlers
{
    public static class GameObjectOps
    {
        // params: name: string, components?: [string] or comma-separated string, transform?: { position:[x,y,z], rotation:[x,y,z], scale:[x,y,z] }
        public static object Create(Dictionary<string, object> parameters)
        {
            string name = TryGetString(parameters, "name");
            if (string.IsNullOrEmpty(name))
                throw new Exception("missing parameter: name");

            var go = new GameObject(name);
            Undo.RegisterCreatedObjectUndo(go, "Create GameObject (MCP)");

            // components
            var componentsList = ExtractComponents(parameters);
            var added = new List<string>();
            var failed = new List<string>();
            foreach (var comp in componentsList)
            {
                var t = ResolveComponentType(comp);
                if (t == null || !typeof(Component).IsAssignableFrom(t))
                {
                    failed.Add(comp);
                    continue;
                }
                go.AddComponent(t);
                added.Add(t.Name);
            }

            // transform
            if (parameters != null && parameters.TryGetValue("transform", out var tval) && tval is Dictionary<string, object> tmap)
            {
                ApplyTransform(go.transform, tmap);
            }

            Selection.activeGameObject = go;
            EditorGUIUtility.PingObject(go);

            return new
            {
                instanceId = go.GetInstanceID(),
                hierarchyPath = GetHierarchyPath(go.transform),
                components = added.ToArray(),
                failedComponents = failed.ToArray(),
                name = go.name
            };
        }

        private static List<string> ExtractComponents(Dictionary<string, object> parameters)
        {
            var list = new List<string>();
            if (parameters == null) return list;
            if (parameters.TryGetValue("components", out var compVal) && compVal != null)
            {
                if (compVal is IEnumerable<object> arr)
                {
                    foreach (var v in arr) if (v != null) list.Add(v.ToString());
                }
                else
                {
                    var s = compVal.ToString();
                    list.AddRange(s.Split(new[] { ',', ';' }, StringSplitOptions.RemoveEmptyEntries).Select(x => x.Trim()));
                }
            }
            return list;
        }

        private static Type ResolveComponentType(string shortOrQualifiedName)
        {
            if (string.IsNullOrEmpty(shortOrQualifiedName)) return null;
            // Try fully-qualified first
            var t = Type.GetType(shortOrQualifiedName);
            if (t != null) return t;

            // Try UnityEngine assembly
            var ue = typeof(Transform).Assembly;
            t = ue.GetType(shortOrQualifiedName);
            if (t != null) return t;

            t = ue.GetType("UnityEngine." + shortOrQualifiedName);
            if (t != null) return t;

            // Try UnityEditor assembly (for editor-only components)
            var ued = typeof(Editor).Assembly;
            t = ued.GetType(shortOrQualifiedName) ?? ued.GetType("UnityEditor." + shortOrQualifiedName);
            return t;
        }

        private static void ApplyTransform(Transform tr, Dictionary<string, object> tmap)
        {
            if (tmap.TryGetValue("position", out var p) && TryVec3(p, out var pos)) tr.position = pos;
            if (tmap.TryGetValue("rotation", out var r) && TryVec3(r, out var euler)) tr.rotation = Quaternion.Euler(euler);
            if (tmap.TryGetValue("scale", out var s) && TryVec3(s, out var scl)) tr.localScale = scl;
        }

        private static bool TryVec3(object v, out Vector3 result)
        {
            result = Vector3.zero;
            if (v is IEnumerable<object> arr)
            {
                var list = arr.Cast<object>().ToList();
                if (list.Count >= 3 && TryFloat(list[0], out var x) && TryFloat(list[1], out var y) && TryFloat(list[2], out var z))
                {
                    result = new Vector3(x, y, z);
                    return true;
                }
            }
            return false;
        }

        private static bool TryFloat(object v, out float f)
        {
            f = 0f;
            if (v is float ff) { f = ff; return true; }
            if (v is double dd) { f = (float)dd; return true; }
            if (v is int ii) { f = ii; return true; }
            if (v != null && float.TryParse(v.ToString(), out var p)) { f = p; return true; }
            return false;
        }

        private static string GetHierarchyPath(Transform t)
        {
            var parts = new System.Collections.Generic.List<string>();
            while (t != null)
            {
                parts.Add(t.name);
                t = t.parent;
            }
            parts.Reverse();
            return string.Join("/", parts);
        }

        private static string TryGetString(Dictionary<string, object> map, string key)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
                return v.ToString();
            return null;
        }
    }
}

