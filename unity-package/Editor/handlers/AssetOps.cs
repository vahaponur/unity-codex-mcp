using System;
using System.Collections.Generic;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge.Handlers
{
    public static class AssetOps
    {
        // params: path?: string, type?: string, search?: string, limit?: int
        public static object ListAssets(Dictionary<string, object> parameters)
        {
            string path = TryGetString(parameters, "path");
            string type = TryGetString(parameters, "type");
            string search = TryGetString(parameters, "search");
            int limit = TryGetInt(parameters, "limit", 100);

            // Compose Unity search filter
            string filter = string.Empty;
            if (!string.IsNullOrEmpty(type))
            {
                filter = $"t:{type}";
            }
            if (!string.IsNullOrEmpty(search))
            {
                if (!string.IsNullOrEmpty(filter)) filter += " ";
                filter += search;
            }

            string[] searchInFolders = null;
            if (!string.IsNullOrEmpty(path))
            {
                searchInFolders = new[] { path };
            }

            var guids = AssetDatabase.FindAssets(filter, searchInFolders);
            var results = new List<object>(Mathf.Min(limit, guids.Length));
            int count = 0;
            foreach (var guid in guids)
            {
                var assetPath = AssetDatabase.GUIDToAssetPath(guid);
                var typeAtPath = AssetDatabase.GetMainAssetTypeAtPath(assetPath);
                string[] labels = Array.Empty<string>();
                try
                {
                    var obj = AssetDatabase.LoadMainAssetAtPath(assetPath);
                    if (obj != null)
                        labels = AssetDatabase.GetLabels(obj);
                }
                catch { }

                results.Add(new
                {
                    path = assetPath,
                    guid,
                    type = typeAtPath != null ? typeAtPath.Name : null,
                    labels,
                });
                count++;
                if (count >= limit) break;
            }
            return new { count = results.Count, results };
        }

        private static string TryGetString(Dictionary<string, object> map, string key)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
                return v.ToString();
            return null;
        }

        private static int TryGetInt(Dictionary<string, object> map, string key, int def)
        {
            if (map != null && map.TryGetValue(key, out var v) && v != null)
            {
                if (v is int i) return i;
                if (int.TryParse(v.ToString(), out var p)) return p;
            }
            return def;
        }
    }
}

