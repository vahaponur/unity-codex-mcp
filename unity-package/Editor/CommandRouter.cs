using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge
{
    public class CommandRouterWindow : EditorWindow
    {
        private Vector2 _scroll;
        [MenuItem("Window/Codex MCP Bridge")]
        public static void ShowWindow()
        {
            var w = GetWindow<CommandRouterWindow>("Codex MCP Bridge");
            w.minSize = new Vector2(320, 420);
        }

        private void OnGUI()
        {
            var client = CodexBridgeClient.Instance;
            GUILayout.Label("Status", EditorStyles.boldLabel);
            EditorGUILayout.LabelField("Connected", client != null && client.IsConnected ? "Yes" : "No");
            EditorGUILayout.LabelField("Transport", client != null ? (client.Transport ?? "-") : "-");
            GUILayout.Space(6);
            if (client != null && !client.IsConnected)
            {
                if (GUILayout.Button("Reconnect"))
                {
                    // Trigger background reconnect
                    // InitializeOnLoad already handles it; toggling playstate or focusing re-triggers attempts
                }
            }
            GUILayout.Space(12);
            GUILayout.Label("Recent", EditorStyles.boldLabel);
            _scroll = EditorGUILayout.BeginScrollView(_scroll);
            if (client != null)
            {
                foreach (var line in client.Recent)
                {
                    EditorGUILayout.LabelField(line, EditorStyles.miniLabel);
                }
            }
            EditorGUILayout.EndScrollView();
        }
    }
}

