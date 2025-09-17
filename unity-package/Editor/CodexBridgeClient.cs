using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Pipes;
using System.Net.Sockets;
using System.Text;
using System.Threading;
using Newtonsoft.Json;
using UnityEditor;
using UnityEngine;

namespace CodexMCPBridge
{
    [InitializeOnLoad]
    public class CodexBridgeClient
    {
        // singleton
        private static CodexBridgeClient _instance;
        public static CodexBridgeClient Instance => _instance;

        // transport
        private Stream _stream;
        private StreamReader _reader;
        private StreamWriter _writer;
        private Thread _recvThread;
        private volatile bool _connected;
        private volatile bool _connecting;
        private string _transport; // "pipe" or "tcp"

        // main-thread processing
        private readonly Queue<UnityCommand> _cmdQueue = new Queue<UnityCommand>();
        private readonly object _lock = new object();

        // UI/status
        private readonly List<string> _recent = new List<string>();
        public IReadOnlyList<string> Recent => _recent.ToArray();
        public bool IsConnected => _connected;
        public bool IsConnecting => _connecting;
        public string Transport => _transport;

        static CodexBridgeClient()
        {
            _instance = new CodexBridgeClient();
            EditorApplication.update += _instance.EditorUpdate;
            _instance.StartBackgroundConnect();
        }

        private void StartBackgroundConnect()
        {
            if (_connecting || _connected) return;
            _connecting = true;
            int attempt = 0;
            EditorApplication.delayCall += TryConnect;

            void TryConnect()
            {
                if (_connected) { _connecting = false; return; }
                attempt++;
                try
                {
                    // Prefer pipe on Windows, fallback TCP
                    if (Application.platform == RuntimePlatform.WindowsEditor)
                    {
                        try
                        {
                            var pipe = new NamedPipeClientStream(".", "UnityCodexMCP", PipeDirection.InOut, PipeOptions.Asynchronous);
                            pipe.Connect(500); // 500ms timeout
                            _stream = pipe;
                            _transport = "pipe";
                        }
                        catch
                        {
                            var tcp = new TcpClient();
                            tcp.Connect("127.0.0.1", 9876);
                            _stream = tcp.GetStream();
                            _transport = "tcp";
                        }
                    }
                    else
                    {
                        var tcp = new TcpClient();
                        tcp.Connect("127.0.0.1", 9876);
                        _stream = tcp.GetStream();
                        _transport = "tcp";
                    }

                    _reader = new StreamReader(_stream, Encoding.UTF8);
                    _writer = new StreamWriter(_stream, Encoding.UTF8) { AutoFlush = true };
                    _connected = true;
                    Log($"Connected via {_transport}");

                    _recvThread = new Thread(RecvLoop) { IsBackground = true };
                    _recvThread.Start();
                    _connecting = false;
                }
                catch (Exception ex)
                {
                    Log($"Connect failed: {ex.Message}");
                    _connected = false;
                    _transport = null;
                    // backoff up to 10s
                    var backoff = Mathf.Min(10f, 0.5f * attempt);
                    EditorApplication.delayCall += () =>
                    {
                        var until = EditorApplication.timeSinceStartup + backoff;
                        EditorApplication.update += WaitThen;
                        void WaitThen()
                        {
                            if (EditorApplication.timeSinceStartup >= until)
                            {
                                EditorApplication.update -= WaitThen;
                                TryConnect();
                            }
                        }
                    };
                }
            }
        }

        private void RecvLoop()
        {
            try
            {
                while (_connected && _reader != null)
                {
                    string line = _reader.ReadLine();
                    if (string.IsNullOrEmpty(line)) continue;
                    UnityCommand cmd = null;
                    try
                    {
                        cmd = JsonConvert.DeserializeObject<UnityCommand>(line);
                    }
                    catch (Exception jex)
                    {
                        Log($"Bad JSON from server: {jex.Message}");
                        continue;
                    }
                    if (cmd == null) continue;
                    lock (_lock)
                    {
                        _cmdQueue.Enqueue(cmd);
                    }
                }
            }
            catch (Exception ex)
            {
                Log($"Recv error: {ex.Message}");
            }
            finally
            {
                SafeClose();
                // auto reconnect
                StartBackgroundConnect();
            }
        }

        private void SafeClose()
        {
            _connected = false;
            try { _reader?.Dispose(); } catch {}
            try { _writer?.Dispose(); } catch {}
            try { _stream?.Dispose(); } catch {}
            _reader = null; _writer = null; _stream = null;
        }

        private void EditorUpdate()
        {
            // process queued commands on main thread
            UnityCommand cmd = null;
            lock (_lock)
            {
                if (_cmdQueue.Count > 0)
                    cmd = _cmdQueue.Dequeue();
            }
            if (cmd != null)
            {
                ProcessCommand(cmd);
            }
        }

        private void ProcessCommand(UnityCommand cmd)
        {
            var resp = new UnityResponse { id = cmd.id, success = true };
            try
            {
                switch (cmd.command)
                {
                    case "heartbeat":
                        resp.result = new { ok = true, t = DateTime.UtcNow.ToString("o") };
                        break;
                    case "get_project_info":
                        resp.result = Handlers.EditorOps.GetProjectInfo();
                        break;
                    case "take_screenshot":
                        resp.result = Handlers.ScreenshotOps.TakeScreenshot(cmd.@params);
                        break;
                    case "generate_mesh":
                        resp.result = Handlers.MeshOps.GenerateMesh(cmd.@params);
                        break;
                    case "list_assets":
                        resp.result = Handlers.AssetOps.ListAssets(cmd.@params);
                        break;
                    case "create_gameobject":
                        resp.result = Handlers.GameObjectOps.Create(cmd.@params);
                        break;
                    case "clear_console":
                        resp.result = Handlers.EditorOps.ClearConsole();
                        break;
                    // extend: list_assets, create_gameobject etc.
                    default:
                        resp.success = false;
                        resp.error = $"Unknown command: {cmd.command}";
                        break;
                }
            }
            catch (Exception ex)
            {
                resp.success = false;
                resp.error = ex.Message;
            }
            SendResponse(resp);
        }

        private void SendResponse(UnityResponse resp)
        {
            if (_writer == null) return;
            try
            {
                var json = JsonConvert.SerializeObject(resp);
                _writer.WriteLine(json);
            }
            catch (Exception ex)
            {
                Log($"Send failed: {ex.Message}");
            }
        }

        public void Disconnect()
        {
            SafeClose();
        }

        public void Log(string message)
        {
            var stamp = DateTime.Now.ToString("HH:mm:ss");
            _recent.Add($"[{stamp}] {message}");
            while (_recent.Count > 200) _recent.RemoveAt(0);
            Debug.Log($"[CodexMCP] {message}");
        }

        // command schema
        [Serializable]
        private class UnityCommand
        {
            public string id;
            public string command;
            public Dictionary<string, object> @params;
        }
        private class UnityResponse
        {
            public string id;
            public bool success;
            public object result;
            public string error;
        }
    }
}
