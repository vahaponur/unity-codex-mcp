using System;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge.Handlers
{
    public static class EditorOps
    {
        public static object GetProjectInfo()
        {
            return new
            {
                projectPath = Application.dataPath,
                projectName = Application.productName,
                unityVersion = Application.unityVersion,
                activeScene = UnityEditor.SceneManagement.EditorSceneManager.GetActiveScene().name
            };
        }

        public static object ClearConsole()
        {
            try
            {
                var logEntriesType = Type.GetType("UnityEditor.LogEntries, UnityEditor");
                var clearMethod = logEntriesType?.GetMethod("Clear", System.Reflection.BindingFlags.Static | System.Reflection.BindingFlags.Public | System.Reflection.BindingFlags.NonPublic);
                clearMethod?.Invoke(null, null);
                return new { cleared = true };
            }
            catch (Exception ex)
            {
                return new { cleared = false, error = ex.Message };
            }
        }
    }
}
