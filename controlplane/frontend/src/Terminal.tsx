import React, { useState, useEffect, useRef } from 'react';
import {
  AppLayout,
  Header,
  SpaceBetween,
  Select,
  TopNavigation,
  SideNavigation,
  ContentLayout,
  Container,
  Box,
} from '@cloudscape-design/components';
import { useNavigate } from 'react-router-dom';
import { Terminal as XTerm } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';

interface ConnectionInfo {
  name: string;
  agent_type: string;
  connected: boolean;
}

const API_BASE = `${window.location.protocol}//${window.location.hostname}:8090`;

function XTermComponent({ selectedInstance, selectedAgentType }: { selectedInstance: string | null; selectedAgentType: string | null }) {
  const terminalRef = useRef<HTMLDivElement>(null);
  const xtermRef = useRef<XTerm | null>(null);
  const commandBuffer = useRef('');

  useEffect(() => {
    if (!terminalRef.current) return;

    const term = new XTerm({
      cursorBlink: true,
      theme: { background: '#0d1117', foreground: '#58a6ff', cursor: '#58a6ff' },
      fontFamily: 'Consolas, Monaco, monospace',
      fontSize: 14,
      rows: 24,
      cols: 100,
    });

    const fitAddon = new FitAddon();
    term.loadAddon(fitAddon);
    term.open(terminalRef.current);

    requestAnimationFrame(() => {
      try { fitAddon.fit(); } catch {}
    });

    if (selectedInstance) {
      term.writeln(`Connected to remote instance: ${selectedInstance}`);
      term.writeln('Commands execute on the remote instance via control plane.\r\n');
      term.write(`${selectedInstance}$ `);
    } else {
      term.writeln('Select an instance from the dropdown above.');
    }

    xtermRef.current = term;

    const handleResize = () => {
      try { fitAddon.fit(); } catch {}
    };
    window.addEventListener('resize', handleResize);

    const onData = term.onData(async (data: string) => {
      if (!selectedInstance) {
        term.writeln('\r\nNo instance selected.');
        return;
      }

      if (data === '\r') {
        const cmd = commandBuffer.current.trim();
        commandBuffer.current = '';
        term.writeln('');
        if (cmd) {
          try {
            const res = await fetch(`${API_BASE}/shell`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ instance_id: selectedInstance, agent_type: selectedAgentType, command: cmd }),
            });
            if (res.ok) {
              const result = await res.json();
              (result.output || '(no output)').split('\n').forEach((line: string) => term.writeln(line));
            } else {
              term.writeln(`Error: ${res.statusText}`);
            }
          } catch (err) {
            term.writeln(`Error: ${err}`);
          }
        }
        term.write(`${selectedInstance}$ `);
      } else if (data === '\x7f' || data === '\b') {
        if (commandBuffer.current.length > 0) {
          commandBuffer.current = commandBuffer.current.slice(0, -1);
          term.write('\b \b');
        }
      } else if (data === '\x03') {
        commandBuffer.current = '';
        term.writeln('^C');
        term.write(`${selectedInstance}$ `);
      } else if (data >= ' ') {
        commandBuffer.current += data;
        term.write(data);
      }
    });

    return () => {
      window.removeEventListener('resize', handleResize);
      onData.dispose();
      term.dispose();
    };
  }, [selectedInstance]);

  return <div ref={terminalRef} style={{ height: '500px', width: '100%' }} />;
}

export default function Terminal() {
  const [connections, setConnections] = useState<ConnectionInfo[]>([]);
  const [selectedInstance, setSelectedInstance] = useState<string | null>(null);
  const [selectedAgentType, setSelectedAgentType] = useState<string | null>(null);
  const navigate = useNavigate();

  useEffect(() => {
    fetch(`${API_BASE}/connections`)
      .then(res => res.json())
      .then(data => setConnections((data || []).filter((c: ConnectionInfo) => c.connected)));
  }, []);

  return (
    <>
      <TopNavigation identity={{ href: '/', title: 'Control Plane' }} utilities={[]} />
      <AppLayout
        navigation={
          <SideNavigation
            header={{ href: '/', text: 'Control Plane' }}
            activeHref="/terminal"
            onFollow={e => { e.preventDefault(); navigate(e.detail.href); }}
            items={[
              { type: 'link', text: 'Connections', href: '/' },
              { type: 'link', text: 'Terminal', href: '/terminal' },
              { type: 'link', text: 'Logs', href: 'https://us-east-1.console.aws.amazon.com/cloudwatch/home?region=us-east-1#logsV2:log-groups/log-group/$252Faws$252Fec2$252FcompanyA', external: true },
            ]}
          />
        }
        toolsHide
        content={
          <ContentLayout header={<Header variant="h1">Remote Terminal</Header>}>
            <SpaceBetween size="l">
              <Box>
                <Select
                  selectedOption={selectedInstance ? { label: `${selectedInstance} (${selectedAgentType})`, value: `${selectedInstance}|${selectedAgentType}` } : null}
                  onChange={({ detail }) => {
                    const val = detail.selectedOption?.value || '';
                    const [name, agentType] = val.split('|');
                    setSelectedInstance(name || null);
                    setSelectedAgentType(agentType || null);
                  }}
                  options={connections.map(c => ({ label: `${c.name} (${c.agent_type})`, value: `${c.name}|${c.agent_type}` }))}
                  placeholder="Select a remote instance"
                />
              </Box>
              <Container>
                <XTermComponent key={`${selectedInstance}-${selectedAgentType}` || 'none'} selectedInstance={selectedInstance} selectedAgentType={selectedAgentType} />
              </Container>
            </SpaceBetween>
          </ContentLayout>
        }
      />
    </>
  );
}
