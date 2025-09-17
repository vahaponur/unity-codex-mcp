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
    }
}

