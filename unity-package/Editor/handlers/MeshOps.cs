using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge.Handlers
{
    public static class MeshOps
    {
        // Expected params:
        //   name: string (required)
        //   vertices: array of {x,y,z} OR JSON string
        //   triangles: array of int OR JSON string
        //   collider: "mesh" | "box" | null (optional)
        public static object GenerateMesh(Dictionary<string, object> parameters)
        {
            if (parameters == null) throw new Exception("missing parameters");
            var name = TryGetString(parameters, "name");
            if (string.IsNullOrEmpty(name)) name = "GeneratedMesh";

            // Parse vertices
            var verts = ParseVertices(parameters.TryGetValue("vertices", out var v) ? v : null);
            if (verts == null || verts.Count == 0)
                throw new Exception("invalid or empty 'vertices'");

            // Parse triangles
            var tris = ParseTriangles(parameters.TryGetValue("triangles", out var t) ? t : null);
            if (tris == null || tris.Length == 0 || tris.Length % 3 != 0)
                throw new Exception("invalid 'triangles' (must be multiple of 3)");

            // Build mesh
            var mesh = new Mesh { name = name };
            if (verts.Count > 65000) mesh.indexFormat = UnityEngine.Rendering.IndexFormat.UInt32;
            mesh.SetVertices(verts);
            mesh.SetTriangles(tris, 0);
            mesh.RecalculateNormals();
            mesh.RecalculateBounds();
            try { mesh.RecalculateTangents(); } catch {}

            // Save as asset
            var dirAbs = Path.Combine(Application.dataPath, "CodexGenerated", "Meshes");
            Directory.CreateDirectory(dirAbs);
            var relPath = $"Assets/CodexGenerated/Meshes/{SanitizeFileName(name)}.asset";
            relPath = MakeUniqueAssetPath(relPath);
            AssetDatabase.CreateAsset(mesh, relPath);
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();

            // Instantiate GameObject
            var go = new GameObject(name);
            var mf = go.AddComponent<MeshFilter>();
            var mr = go.AddComponent<MeshRenderer>();
            mf.sharedMesh = mesh;

            // Assign material to avoid pink
            var matInfo = GetOrCreateMaterial(parameters);
            if (matInfo.mat != null)
            {
                mr.sharedMaterial = matInfo.mat;
            }

            var colliderOpt = TryGetString(parameters, "collider");
            if (!string.IsNullOrEmpty(colliderOpt))
            {
                if (string.Equals(colliderOpt, "mesh", StringComparison.OrdinalIgnoreCase))
                {
                    var mc = go.AddComponent<MeshCollider>();
                    mc.sharedMesh = mesh;
                }
                else if (string.Equals(colliderOpt, "box", StringComparison.OrdinalIgnoreCase))
                {
                    go.AddComponent<BoxCollider>();
                }
            }

            Selection.activeGameObject = go;
            EditorGUIUtility.PingObject(go);

            var b = mesh.bounds;
            return new
            {
                meshAsset = relPath,
                gameObject = go.name,
                vertexCount = mesh.vertexCount,
                triangleCount = mesh.triangles.Length / 3,
                bounds = new { center = ToArray(b.center), size = ToArray(b.size) },
                materialPath = matInfo.path
            };
        }

        private struct MaterialInfo { public Material mat; public string path; }

        // If parameters contains "materialPath", tries to load it.
        // Otherwise returns (and creates if needed) a default material under Assets/CodexGenerated/Materials/DefaultMesh.mat
        private static MaterialInfo GetOrCreateMaterial(Dictionary<string, object> parameters)
        {
            // 1) Explicit material path
            var explicitPath = TryGetString(parameters, "materialPath") ?? TryGetString(parameters, "material");
            if (!string.IsNullOrEmpty(explicitPath))
            {
                var loaded = AssetDatabase.LoadAssetAtPath<Material>(explicitPath);
                if (loaded != null) return new MaterialInfo { mat = loaded, path = explicitPath };
            }

            // 2) Default material path
            var relDir = "Assets/CodexGenerated/Materials";
            var relPath = relDir + "/DefaultMesh.mat";
            var existing = AssetDatabase.LoadAssetAtPath<Material>(relPath);
            if (existing != null)
            {
                EnsureDoubleSided(existing);
                EditorUtility.SetDirty(existing);
                AssetDatabase.SaveAssets();
                AssetDatabase.Refresh();
                return new MaterialInfo { mat = existing, path = relPath };
            }

            // Ensure directory exists
            var absDir = Path.Combine(Application.dataPath, "CodexGenerated", "Materials");
            Directory.CreateDirectory(absDir);

            // 3) Choose a shader compatible with current pipeline
            Shader shader = null;
            // Try common candidates
            var candidates = new[] {
                "Universal Render Pipeline/Lit",
                "HDRP/Lit",
                "Standard",
                "Unlit/Color"
            };
            foreach (var sh in candidates)
            {
                shader = Shader.Find(sh);
                if (shader != null) break;
            }
            if (shader == null)
            {
                // Last resort: built-in default shader
                shader = Shader.Find("Standard");
            }

            var mat = new Material(shader);
            // Set a neutral gray color if supported
            try
            {
                if (mat.HasProperty("_BaseColor")) mat.SetColor("_BaseColor", new Color(0.7f, 0.7f, 0.75f, 1f));
                else if (mat.HasProperty("_Color")) mat.SetColor("_Color", new Color(0.7f, 0.7f, 0.75f, 1f));
            }
            catch {}

            EnsureDoubleSided(mat);

            AssetDatabase.CreateAsset(mat, relPath);
            AssetDatabase.SaveAssets();
            AssetDatabase.Refresh();
            return new MaterialInfo { mat = mat, path = relPath };
        }

        private static void EnsureDoubleSided(Material mat)
        {
            try
            {
                // Common culling properties across pipelines
                if (mat.HasProperty("_Cull")) mat.SetInt("_Cull", (int)UnityEngine.Rendering.CullMode.Off);
                if (mat.HasProperty("_CullMode")) mat.SetInt("_CullMode", (int)UnityEngine.Rendering.CullMode.Off);

                // Some shaders use Render Face enum
                if (mat.HasProperty("_RenderFace"))
                {
                    // 0: Front, 1: Back, 2: Both (commonly in URP)
                    mat.SetInt("_RenderFace", 2);
                }

                // HDRP double-sided flag (if present)
                if (mat.HasProperty("_DoubleSidedEnable")) mat.SetFloat("_DoubleSidedEnable", 1f);
                if (mat.HasProperty("_DoubleSidedGI")) mat.SetFloat("_DoubleSidedGI", 1f);

                // Enable common keyword guard
                mat.EnableKeyword("_DOUBLESIDED_ON");
            }
            catch { }
        }

        private static string SanitizeFileName(string name)
        {
            foreach (var c in Path.GetInvalidFileNameChars()) name = name.Replace(c, '_');
            return name;
        }

        private static string MakeUniqueAssetPath(string path)
        {
            return AssetDatabase.GenerateUniqueAssetPath(path);
        }

        private static List<Vector3> ParseVertices(object src)
        {
            if (src == null) return null;
            try
            {
                if (src is string s)
                {
                    var arr = JArray.Parse(s);
                    return arr.Select(ToVec3FromJToken).ToList();
                }
                if (src is IEnumerable<object> list)
                {
                    var result = new List<Vector3>();
                    foreach (var item in list)
                    {
                        if (item is JObject jobj) result.Add(ToVec3FromJObject(jobj));
                        else if (item is Dictionary<string, object> map) result.Add(ToVec3FromMap(map));
                    }
                    return result;
                }
            }
            catch (Exception ex)
            {
                throw new Exception($"failed to parse 'vertices': {ex.Message}");
            }
            return null;
        }

        private static int[] ParseTriangles(object src)
        {
            if (src == null) return null;
            try
            {
                if (src is string s)
                {
                    var arr = JArray.Parse(s);
                    return arr.Select(x => (int)x).ToArray();
                }
                if (src is IEnumerable<object> list)
                {
                    return list.Select(ToInt).ToArray();
                }
            }
            catch (Exception ex)
            {
                throw new Exception($"failed to parse 'triangles': {ex.Message}");
            }
            return null;
        }

        private static Vector3 ToVec3FromJToken(JToken t)
        {
            if (t is JObject o) return ToVec3FromJObject(o);
            throw new Exception("vertex must be an object {x,y,z}");
        }
        private static Vector3 ToVec3FromJObject(JObject o)
        {
            return new Vector3((float)o.Value<double>("x"), (float)o.Value<double>("y"), (float)o.Value<double>("z"));
        }
        private static Vector3 ToVec3FromMap(Dictionary<string, object> map)
        {
            return new Vector3(TryFloat(map, "x"), TryFloat(map, "y"), TryFloat(map, "z"));
        }
        private static int ToInt(object v)
        {
            if (v is int i) return i;
            if (v is long l) return (int)l;
            if (v is double d) return (int)d;
            if (v != null && int.TryParse(v.ToString(), out var p)) return p;
            throw new Exception("triangle index must be int");
        }
        private static float TryFloat(Dictionary<string, object> map, string key)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
            {
                if (v is float ff) return ff;
                if (v is double dd) return (float)dd;
                if (v is int ii) return ii;
                if (float.TryParse(v.ToString(), out var p)) return p;
            }
            return 0f;
        }
        private static float[] ToArray(Vector3 v) => new[] { v.x, v.y, v.z };

        private static string TryGetString(Dictionary<string, object> map, string key)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
                return v.ToString();
            return null;
        }
    }
}
