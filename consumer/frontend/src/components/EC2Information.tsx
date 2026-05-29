import React, { useState, useEffect } from "react";
import {
  Container,
  SpaceBetween,
  Cards,
  Box,
  Header,
  Grid,
  Badge,
  Spinner,
  KeyValuePairs,
  Table
} from "@cloudscape-design/components";

const EC2Information: React.FC = () => {
  const [metadata, setMetadata] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), 30000);

    fetch(`${window.location.protocol}//${window.location.hostname}:8080/ec2/metadata`, {
      signal: controller.signal
    })
      .then(res => res.json())
      .then(data => {
        clearTimeout(timeoutId);
        setMetadata(data);
        setLoading(false);
      })
      .catch(err => {
        clearTimeout(timeoutId);
        setError(err.name === 'AbortError' ? 'Request timeout' : err.message);
        setLoading(false);
      });
  }, []);

  if (loading) return <Container><Spinner /></Container>;
  if (error) return <Container>Error: {error}</Container>;
  if (!metadata) return <Container>No metadata available</Container>;

  const hasContent = (obj: any) => obj && Object.keys(obj).length > 0;

  const formatLabel = (key: string) => {
    const labelMap: Record<string, string> = {
      kernelVersion: "Kernel Version",
      os: "Operating System",
      nvidia: "NVIDIA Info",
      cudaVersion: "CUDA Version",
      driverVersion: "Driver Version",
      nvmlVersion: "NVML Version",
      smiVersion: "SMI Version",
      internet: "Internet",
      s3: "S3",
      user: "User",
      pid: "Process ID",
      "amazon-ssm-agent": "Amazon SSM Agent",
      "cloud-init": "Cloud Init",
      "cloud-init-cfg-ec2": "Cloud Init EC2 Config",
      "ec2-instance-connect": "EC2 Instance Connect",
      "openssh-server": "OpenSSH Server",
      "update-motd": "Update MOTD"
    };
    return labelMap[key] || key.replace(/([A-Z])/g, ' $1').replace(/^./, str => str.toUpperCase());
  };

  const flattenSystemInfo = (systemInfo: any) => {
    if (!systemInfo) return null;
    const { nvidia, packages, args, ...rest } = systemInfo;
    return rest;
  };

  const infrastructureData = [
    {
      id: "instance-id",
      title: "Instance ID",
      content: metadata.instanceId || "No Information Available",
      type: "simple",
      status: metadata.instanceId ? "active" : "unknown"
    },
    {
      id: "instance-type",
      title: "Instance Type",
      content: metadata.instanceType || "No Information Available",
      type: "simple",
      status: metadata.instanceType ? "active" : "unknown"
    },
    {
      id: "ami-id",
      title: "AMI ID",
      content: metadata.amiId || "No Information Available",
      type: "simple",
      status: metadata.amiId ? "active" : "unknown"
    },
    {
      id: "region-az",
      title: "Region / AZ",
      content: metadata.region || metadata.availabilityZone ? `${metadata.region || "N/A"} / ${metadata.availabilityZone || "N/A"}` : "No Information Available",
      type: "simple",
      status: metadata.region || metadata.availabilityZone ? "active" : "unknown"
    },
    {
      id: "public-ip",
      title: "Public IP",
      content: metadata.instanceDetails?.publicIpAddress || "No Information Available",
      type: "simple",
      status: metadata.instanceDetails?.publicIpAddress ? "active" : "unknown"
    },
    {
      id: "private-ip",
      title: "Private IP",
      content: metadata.instanceDetails?.privateIpAddress || "No Information Available",
      type: "simple",
      status: metadata.instanceDetails?.privateIpAddress ? "active" : "unknown"
    },
    {
      id: "hostname",
      title: "Hostname",
      content: metadata.hostname || "No Information Available",
      type: "simple",
      status: metadata.hostname ? "active" : "unknown"
    },
    {
      id: "connectivity",
      title: "Connectivity",
      content: metadata.connectivity,
      type: "keyvalue",
      
      status: metadata.connectivity?.internet || !metadata.connectivity?.s3 ? "alert" : "connected"
    },
    {
      id: "system-info",
      title: "System Info",
      content: flattenSystemInfo(metadata.systemInfo),
      type: "keyvalue",
      status: metadata.systemInfo ? "active" : "unknown"
    },
    {
      id: "nvidia-info",
      title: "NVIDIA Info",
      content: metadata.systemInfo?.nvidia,
      type: "keyvalue",
      status: metadata.systemInfo?.nvidia ? "active" : "unknown",
      columns: 2
    },
    {
      id: "packages",
      title: "Installed Packages",
      content: metadata.systemInfo?.packages,
      type: "keyvalue",
      status: metadata.systemInfo?.packages && Object.values(metadata.systemInfo.packages).some((v: any) => v === true) ? "alert" : "active",
      columns: 2
    }
  ];

  const getStatusColor = (status: string) => {
    switch (status) {
      case "running":
      case "active":
      case "connected":
        return "green";
      case "configured":
        return "blue";
      case "disconnected":
      case "alert":
        return "red";
      default:
        return "grey";
    }
  };

  return (
    <SpaceBetween size="l">
      <Container>
        <Grid gridDefinition={[{ colspan: 12 }]}>
          <Cards
          cardDefinition={{
            header: item => (
              <SpaceBetween direction="horizontal" size="s">
                <Header variant="h3">{item.title}</Header>
                <Badge color={getStatusColor(item.status)}>{item.status}</Badge>
              </SpaceBetween>
            ),
            sections: [
              {
                content: item => (
                  item.type === "simple" ? (
                    <div style={{
                      backgroundColor: "#ffffff",
                      border: "2px solid #e9ecef",
                      padding: "16px",
                      borderRadius: "8px",
                      fontFamily: "monospace",
                      fontSize: "16px",
                      fontWeight: "bold",
                      color: "#0972d3",
                      textAlign: "center"
                    }}>
                      {item.content}
                    </div>
                  ) : item.type === "keyvalue" ? (
                    hasContent(item.content) ? (
                      <KeyValuePairs
                        columns={item.columns || 1}
                        items={Object.entries(item.content).map(([key, value]) => ({
                          label: formatLabel(key),
                          value: typeof value === 'object' ? JSON.stringify(value) : String(value)
                        }))}
                      />
                    ) : (
                      <div style={{
                        backgroundColor: "#ffffff",
                        border: "2px solid #e9ecef",
                        padding: "16px",
                        borderRadius: "8px",
                        fontFamily: "monospace",
                        fontSize: "16px",
                        fontWeight: "bold",
                        color: "#0972d3",
                        textAlign: "center"
                      }}>
                        No Information Available
                      </div>
                    )
                  ) : (
                    <pre style={{
                      backgroundColor: "#f8f9fa",
                      border: "1px solid #e9ecef",
                      padding: "16px",
                      borderRadius: "8px",
                      overflow: "auto",
                      margin: 0,
                      fontFamily: "'Courier New', monospace",
                      fontSize: "13px",
                      lineHeight: "1.4",
                      boxShadow: "inset 0 1px 3px rgba(0,0,0,0.1)"
                    }}>
                      {item.content}
                    </pre>
                  )
                )
              }
            ]
          }}
          items={infrastructureData}
          trackBy="id"
          cardsPerRow={[
            { cards: 1 },
            { minWidth: 500, cards: 2 },
            { minWidth: 800, cards: 3 }
          ]}
        />
        </Grid>
      </Container>
      <Container header={<Header variant="h2">Security Groups</Header>}>
        {metadata.instanceDetails?.securityGroupDetails?.length > 0 ? (
          <Table
            columnDefinitions={[
              { header: "Group Name", cell: (item: any) => item.groupName || "N/A" },
              { header: "Group ID", cell: (item: any) => item.groupId || "N/A" },
              { header: "Description", cell: (item: any) => item.description || "N/A" },
              { header: "Ingress Rules", cell: (item: any) => 
                item.ingressRules?.map((rule: any, idx: number) => (
                  <div key={idx}>
                    {rule.protocol} | Port: {rule.portRange} | Sources: {rule.sources?.join(", ") || "N/A"}
                  </div>
                )) || "N/A"
              },
              { header: "Egress Rules", cell: (item: any) => 
                item.egressRules?.map((rule: any, idx: number) => (
                  <div key={idx}>
                    {rule.protocol} | Port: {rule.portRange} | Destinations: {rule.destinations?.join(", ") || "N/A"}
                  </div>
                )) || "N/A"
              }
            ]}
            items={metadata.instanceDetails.securityGroupDetails}
            variant="embedded"
          />
        ) : (
          <Box textAlign="center" padding="l">No Information Available</Box>
        )}
      </Container>
    </SpaceBetween>
  );
};

export default EC2Information;