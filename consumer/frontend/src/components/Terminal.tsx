import React, { useEffect, useRef } from "react";
import { Container, Flashbar } from "@cloudscape-design/components";
import { Terminal as XTerm } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";

const Terminal: React.FC = () => {
  const terminalRef = useRef<HTMLDivElement>(null);
  const xtermRef = useRef<XTerm | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const [error, setError] = React.useState<string>("");

  useEffect(() => {
    if (!terminalRef.current || xtermRef.current) return;

    const xterm = new XTerm({
      cursorBlink: true,
      fontSize: 14,
      fontFamily: "monospace",
      theme: { background: "#1a1a1a", foreground: "#ffffff" },
    });
    const fitAddon = new FitAddon();
    xterm.loadAddon(fitAddon);
    xterm.open(terminalRef.current);
    fitAddon.fit();
    xtermRef.current = xterm;

    const wsUrl = `ws://${window.location.hostname}:8080/ws/terminal`;
    const ws = new WebSocket(wsUrl);
    wsRef.current = ws;

    ws.onopen = () => xterm.writeln("Connected to terminal...\r\n");
    ws.onmessage = (e) => xterm.write(e.data);
    ws.onerror = () => setError("WebSocket connection failed");
    ws.onclose = () => xterm.writeln("\r\n[Connection closed]");

    xterm.onData((data) => ws.readyState === WebSocket.OPEN && ws.send(data));

    const handleResize = () => fitAddon.fit();
    window.addEventListener("resize", handleResize);

    return () => {
      window.removeEventListener("resize", handleResize);
      ws.close();
      xterm.dispose();
      xtermRef.current = null;
    };
  }, []);

  return (
    <Container>
      {error && (
        <Flashbar items={[{ type: "error", content: error, dismissible: true, onDismiss: () => setError("") }]} />
      )}
      <div ref={terminalRef} style={{ height: "500px", backgroundColor: "#1a1a1a", padding: "8px" }} />
    </Container>
  );
};

export default Terminal;
