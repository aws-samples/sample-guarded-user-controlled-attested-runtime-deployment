import React, { useState, useEffect, useCallback } from 'react';
import '@cloudscape-design/global-styles/index.css';
import { BrowserRouter, Routes, Route, useNavigate } from 'react-router-dom';
import {
  AppLayout,
  Table,
  Header,
  Button,
  SpaceBetween,
  StatusIndicator,
  Box,
  Modal,
  Flashbar,
  FlashbarProps,
  CollectionPreferences,
  TopNavigation,
  SideNavigation,
  ContentLayout,
} from '@cloudscape-design/components';
import Terminal from './Terminal';

interface ConnectionInfo {
  name: string;
  agent_type: string;
  remote_addr: string;
  last_ping: string;
  last_msg_sent: string;
  last_msg_sent_at: string;
  last_msg_received: string;
  last_msg_received_at: string;
  heartbeat_count: number;
  validated: boolean;
  connected: boolean;
  connected_at: string;
  disconnected_at?: string;
}

const API_BASE = `${window.location.protocol}//${window.location.hostname}:8090`;

const COLUMN_DEFINITIONS = [
  { id: 'name', header: 'Instance ID', cell: (item: ConnectionInfo) => item.name },
  { id: 'agent_type', header: 'Agent Type', cell: (item: ConnectionInfo) => item.agent_type || '-' },
  { id: 'status', header: 'Status', cell: (item: ConnectionInfo) => <StatusIndicator type={item.connected ? 'success' : 'stopped'}>{item.connected ? 'Connected' : 'Disconnected'}</StatusIndicator> },
  { id: 'validated', header: 'Validated', cell: (item: ConnectionInfo) => <StatusIndicator type={item.validated ? 'success' : 'warning'}>{item.validated ? 'Yes' : 'No'}</StatusIndicator> },
  { id: 'remote_addr', header: 'Remote Address', cell: (item: ConnectionInfo) => item.remote_addr },
  { id: 'heartbeat', header: 'Heartbeats', cell: (item: ConnectionInfo) => item.heartbeat_count },
  { id: 'last_msg_sent', header: 'Last Msg Sent', cell: (item: ConnectionInfo) => item.last_msg_sent || '-' },
  { id: 'last_msg_sent_at', header: 'Sent At', cell: (item: ConnectionInfo) => item.last_msg_sent_at ? new Date(item.last_msg_sent_at).toLocaleString() : '-' },
  { id: 'last_msg_received', header: 'Last Msg Received', cell: (item: ConnectionInfo) => item.last_msg_received || '-' },
  { id: 'last_msg_received_at', header: 'Received At', cell: (item: ConnectionInfo) => item.last_msg_received_at ? new Date(item.last_msg_received_at).toLocaleString() : '-' },
  { id: 'last_ping', header: 'Last Ping', cell: (item: ConnectionInfo) => item.last_ping ? new Date(item.last_ping).toLocaleString() : '-' },
  { id: 'connected_at', header: 'Connected At', cell: (item: ConnectionInfo) => item.connected_at ? new Date(item.connected_at).toLocaleString() : '-' },
];

const DEFAULT_VISIBLE = ['name', 'agent_type', 'status', 'validated', 'remote_addr', 'heartbeat', 'last_msg_sent', 'last_msg_received', 'last_ping', 'connected_at'];

function Connections() {
  const [connections, setConnections] = useState<ConnectionInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [selectedItems, setSelectedItems] = useState<ConnectionInfo[]>([]);
  const [showShutdownModal, setShowShutdownModal] = useState(false);
  const [showTerminateModal, setShowTerminateModal] = useState(false);
  const [notifications, setNotifications] = useState<FlashbarProps.MessageDefinition[]>([]);
  const [visibleColumns, setVisibleColumns] = useState(DEFAULT_VISIBLE);
  const navigate = useNavigate();

  const fetchConnections = useCallback(async () => {
    try {
      const res = await fetch(`${API_BASE}/connections`);
      const data = await res.json();
      setConnections(data || []);
    } catch {
      addNotification('error', 'Failed to fetch connections');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchConnections();
    const interval = setInterval(fetchConnections, 5000);
    return () => clearInterval(interval);
  }, [fetchConnections]);

  const addNotification = (type: 'success' | 'error', content: string) => {
    const id = Date.now().toString();
    setNotifications(prev => [...prev, { type, content, id, dismissible: true, onDismiss: () => setNotifications(n => n.filter(x => x.id !== id)) }]);
  };

  const handleShutdownAll = async () => {
    setShowShutdownModal(false);
    try {
      await fetch(`${API_BASE}/shutdown`, { method: 'POST' });
      addNotification('success', 'Shutdown broadcast sent');
      fetchConnections();
    } catch {
      addNotification('error', 'Failed to send shutdown');
    }
  };

  const handleTerminate = async () => {
    setShowTerminateModal(false);
    for (const item of selectedItems) {
      try {
        await fetch(`${API_BASE}/terminate`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ instance_id: item.name, agent_type: item.agent_type }),
        });
        addNotification('success', `Terminated ${item.name}`);
      } catch {
        addNotification('error', `Failed to terminate ${item.name}`);
      }
    }
    setSelectedItems([]);
    fetchConnections();
  };

  return (
    <>
      <TopNavigation identity={{ href: '/', title: 'Control Plane' }} utilities={[]} />
      <AppLayout
        navigation={
          <SideNavigation
            header={{ href: '/', text: 'Control Plane' }}
            activeHref="/"
            onFollow={e => { e.preventDefault(); navigate(e.detail.href); }}
            items={[
              { type: 'link', text: 'Connections', href: '/' },
              { type: 'link', text: 'Terminal', href: '/terminal' },
              { type: 'link', text: 'Logs', href: 'https://us-east-1.console.aws.amazon.com/cloudwatch/home?region=us-east-1#logsV2:log-groups/log-group/$252Faws$252Fec2$252FcompanyA', external: true },
            ]}
          />
        }
        toolsHide
        notifications={<Flashbar items={notifications} />}
        content={
          <ContentLayout header={<Header variant="h1">Control Plane Connections</Header>}>
            <Table
              header={
                <Header
                  actions={
                    <SpaceBetween direction="horizontal" size="xs">
                      <Button onClick={fetchConnections} iconName="refresh">Refresh</Button>
                      <Button onClick={() => setShowTerminateModal(true)} disabled={!selectedItems.filter(i => i.connected).length}>Terminate</Button>
                      <Button variant="primary" onClick={() => setShowShutdownModal(true)}>Shutdown All</Button>
                    </SpaceBetween>
                  }
                >
                  Instances
                </Header>
              }
              loading={loading}
              loadingText="Loading connections"
              items={connections}
              selectionType="multi"
              selectedItems={selectedItems}
              onSelectionChange={({ detail }) => setSelectedItems(detail.selectedItems)}
              trackBy={item => `${item.name}-${item.remote_addr}-${item.connected_at}`}
              empty={<Box textAlign="center">No connections</Box>}
              columnDefinitions={COLUMN_DEFINITIONS}
              visibleColumns={visibleColumns}
              preferences={
                <CollectionPreferences
                  title="Preferences"
                  confirmLabel="Confirm"
                  cancelLabel="Cancel"
                  preferences={{ visibleContent: visibleColumns }}
                  onConfirm={({ detail }) => setVisibleColumns([...(detail.visibleContent || DEFAULT_VISIBLE)])}
                  visibleContentPreference={{
                    title: 'Visible columns',
                    options: [{ label: 'Columns', options: COLUMN_DEFINITIONS.map(c => ({ id: c.id, label: c.header as string })) }],
                  }}
                />
              }
            />
          </ContentLayout>
        }
      />
      <Modal visible={showShutdownModal} onDismiss={() => setShowShutdownModal(false)} header="Confirm Shutdown All"
        footer={<SpaceBetween direction="horizontal" size="xs"><Button onClick={() => setShowShutdownModal(false)}>Cancel</Button><Button variant="primary" onClick={handleShutdownAll}>Shutdown All</Button></SpaceBetween>}>
        Are you sure you want to shutdown all connected instances?
      </Modal>
      <Modal visible={showTerminateModal} onDismiss={() => setShowTerminateModal(false)} header="Confirm Terminate"
        footer={<SpaceBetween direction="horizontal" size="xs"><Button onClick={() => setShowTerminateModal(false)}>Cancel</Button><Button variant="primary" onClick={handleTerminate}>Terminate</Button></SpaceBetween>}>
        Terminate {selectedItems.length} selected instance(s)?
      </Modal>
    </>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<Connections />} />
        <Route path="/terminal" element={<Terminal />} />
      </Routes>
    </BrowserRouter>
  );
}
