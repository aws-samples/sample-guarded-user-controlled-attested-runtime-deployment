import React, { useState, useEffect } from "react";
import {
  Container,
  SpaceBetween,
  ExpandableSection,
  Box,
  Spinner,
  ColumnLayout,
  Popover,
  Icon,
  Flashbar
} from "@cloudscape-design/components";
import { X509Certificate } from "@peculiar/x509";

interface CertificateInfo {
  name: string;
  subject: string;
  issuer: string;
  not_before: string;
  not_after: string;
  key_usage?: string;
  basic_constraints?: string;
  serialNumber?: string;
  extensions: {name: string, value: string}[]
}

const decodeCert2 = (certText: string, setClientErrorMessage: React.Dispatch<React.SetStateAction<string>>): CertificateInfo | null => {
  try {
    const binaryDer = atob(certText.replace(/\s/g, ''));
    const der = new Uint8Array(binaryDer.length);
    for (let i = 0; i < binaryDer.length; i++) der[i] = binaryDer.charCodeAt(i);
    
    const cert = new X509Certificate(der);
    const cn = cert.subject.split(',').find((s: string) => s.includes('CN='))?.split('=')[1]?.trim() || 'Unknown';
    const decoder = new TextDecoder('utf-8');
    
    return {
      name: cn,
      subject: cert.subject,
      issuer: cert.issuerName.toString(),
      not_before: cert.notBefore.toISOString(),
      not_after: cert.notAfter.toISOString(),
      serialNumber: cert.serialNumber,
      extensions: cert.extensions.map((e: any) => ({
        name: e.name,
        value: decoder.decode(e.value)
      }))
    };
  } catch (e) {
    console.log(e);
    setClientErrorMessage("Client: Unable to parse certificates")
    return null;
  }
};

const TPMInformation: React.FC = () => {
  const [data, setData] = useState<any>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false)
  const [respError,setRespError] = useState(false)
  const [clientError,setClientError] = useState(false)
  const [clientErrorMessage,setClientErrorMessage] = useState("")
  const pcrDescriptions: Record<string, string> = {
    "0": "Core Root of Trust for Measurement (CRTM), BIOS, and platform extensions",
    "1": "Platform and motherboard configuration and data",
    "2": "Option ROM code",
    "3": "Option ROM configuration and data",
    "4": "Master Boot Record (MBR) code or UEFI Boot Manager code",
    "5": "Master Boot Record (MBR) partition table or GPT/EFI partition table",
    "6": "State transition and wake events",
    "7": "Platform manufacturer specific measurements",
    "8": "Kernel command line and initial RAM disk",
    "9": "Kernel and initial RAM disk",
    "10": "Application-specific measurements",
    "11": "BitLocker access control",
    "12": "Data events and highly volatile data",
    "13": "Boot Module Details",
    "14": "Boot Authorities",
    "15": "Data events and highly volatile data",
    "16": "Debug events",
    "17": "Dynamic CRTM",
    "18": "Platform specific",
    "19": "Platform specific",
    "20": "Platform specific",
    "21": "Platform specific",
    "22": "Platform specific",
    "23": "Application support"
  };

  useEffect(() => {
    const nonce = Array.from(crypto.getRandomValues(new Uint8Array(32)))
      .map(b => b.toString(16).padStart(2, '0'))
      .join('');
    
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), 30000);
    
    fetch(`${window.location.protocol}//${window.location.hostname}:8080/attestation?nonce=${nonce}`, {
      signal: controller.signal
    })
      .then(res => res.json())
      .then(data => {
        clearTimeout(timeoutId);
        setData(data);
        if (data?.validation?.error_message) setRespError(true);
        setLoading(false);
      })
      .catch(err => {
        clearTimeout(timeoutId);
        setError(err.name === 'AbortError' ? 'Request timeout - 30 seconds' : err.message);
        setLoading(false);
      });
  }, []);

  if (loading) return <Container><Spinner /></Container>;
  if (error) return <Container>Error: {error}</Container>;
  if (!data?.attestation_document) return <Container>No data available</Container>;

  const doc = data.attestation_document;
  const decodedCerts: CertificateInfo[] = (doc.cabundle || []).map((cert: any) => decodeCert2(cert,setClientErrorMessage)).filter(Boolean);
  // console.log(decodedCerts);
  return (
    <>
    <div>
        {respError && (
        <Flashbar items={[{
          type: "error",
          dismissible: true,
          onDismiss: () => setRespError(false),
          content: data.validation.error_message
        }]} />
      )}
    </div>
        <div>
        {clientError && (
        <Flashbar items={[{
          type: "error",
          dismissible: true,
          onDismiss: () => setClientError(false),
          content: clientErrorMessage
        }]} />
      )}
    </div>
      <Container>
        
      <SpaceBetween direction="vertical" size="l">
        <Container header={
          <div style={{ display: "flex", alignItems: "center", gap: "8px" }}>
            <span>Attestation Validation Levels</span>
            <Popover
              header="AWS Nitro Enclaves Attestation Validation"
              content={
                <div>
                  Learn about the three validation levels for AWS Nitro Enclaves attestation documents.
                  <a href="https://aws.amazon.com/blogs/compute/validating-attestation-documents-produced-by-aws-nitro-enclaves/" target="_blank" rel="noopener noreferrer" style={{ display: "block", marginTop: "8px" }}>
                    View AWS Blog Post →
                  </a>
                </div>
              }
              triggerType="custom"
            >
              <Icon name="status-info" variant="link" />
            </Popover>
          </div>
        }>
          <ColumnLayout columns={3} variant="text-grid">
            <Box>
              <div style={{ display: "flex", alignItems: "center", gap: "4px" }}>
                <Box variant="awsui-key-label">Syntactical Validation</Box>
                <Popover
                  header="Syntactical Validation"
                  content="Verifies the attestation document structure follows the correct CBOR format and contains all required fields."
                  triggerType="custom"
                >
                  <Icon name="status-info" variant="link" />
                </Popover>
              </div>
              <div style={{ color: data.validation.syntactical_validation ? "green" : "red" }}>
                {data.validation.syntactical_validation ? "✓ Passed" : "✗ Failed"}
              </div>
            </Box>
            <Box>
              <div style={{ display: "flex", alignItems: "center", gap: "4px" }}>
                <Box variant="awsui-key-label">Semantic Validation</Box>
                <Popover
                  header="Semantic Validation"
                  content="Verifies the attestation document values are valid (e.g., PCR values are correct length, timestamps are reasonable)."
                  triggerType="custom"
                >
                  <Icon name="status-info" variant="link" />
                </Popover>
              </div>
              <div style={{ color: data.validation.semantic_validation ? "green" : "red" }}>
                {data.validation.semantic_validation ? "✓ Passed" : "✗ Failed"}
              </div>
            </Box>
            <Box>
              <div style={{ display: "flex", alignItems: "center", gap: "4px" }}>
                <Box variant="awsui-key-label">Cryptographic Validation</Box>
                <Popover
                  header="Cryptographic Validation"
                  content="Verifies the attestation document signature using the certificate chain back to the AWS Nitro root certificate."
                  triggerType="custom"
                >
                  <Icon name="status-info" variant="link" />
                </Popover>
              </div>
              <div style={{ color: data.validation.cryptographic_validation ? "green" : "red" }}>
                {data.validation.cryptographic_validation ? "✓ Passed" : "✗ Failed"}
              </div>
            </Box>
          </ColumnLayout>
        </Container>

        <Container header="Verification Status">
          <ColumnLayout columns={3} variant="text-grid">
            <Box>
              <Box variant="awsui-key-label">Certificate Chain Status</Box>
              <div style={{ color: data.validation.chain_to_root === true ? "green" : data.validation.chain_to_root === false ? "red" : "inherit" }}>
                {data.validation.chain_to_root === true ? "Valid" : data.validation.chain_to_root === false ? "Invalid" : "Unknown"}
              </div>
            </Box>
            <Box>
              <Box variant="awsui-key-label">Root Verified</Box>
              <div>{data.validation.trusted_root ? "✓ Yes" : "✗ No"}</div>
            </Box>
            <Box>
              <Box variant="awsui-key-label">Chain Verified</Box>
              <div>{data.validation.chain_to_root ? "✓ Yes" : "✗ No"}</div>
            </Box>
            <Box>
              <Box variant="awsui-key-label">Attestation Signature Verified</Box>
              <div>{data.validation.signature_verified ? "✓ Yes" : "✗ No"}</div>
            </Box>
            {data.validation.root_fingerprint && (
              <Box>
                <div style={{ display: "flex", alignItems: "center", gap: "4px" }}>
                  <Box variant="awsui-key-label">Root Certificate Fingerprint (SHA256)</Box>
                  <Popover
                    header="Verify Root Certificate"
                    content={
                      <div>
                        You can compare this fingerprint with the official AWS Nitro Enclaves root certificate.
                        <a href="https://docs.aws.amazon.com/enclaves/latest/user/verify-root.html#validation-process" target="_blank" rel="noopener noreferrer" style={{ display: "block", marginTop: "8px" }}>
                          View AWS Documentation →
                        </a>
                      </div>
                    }
                    triggerType="custom"
                  >
                    <Icon name="status-info" variant="link" />
                  </Popover>
                </div>
                <code style={{ fontSize: "12px", wordBreak: "break-all" }}>
                  {data.validation.root_fingerprint.match(/.{1,2}/g)?.join(':').toUpperCase()}
                </code>
              </Box>
            )}
            <Box>
              <Box variant="awsui-key-label">Module ID</Box>
              <div>{doc.module_id || "N/A"}</div>
            </Box>
            <Box>
              <Box variant="awsui-key-label">Digest</Box>
              <div>{doc.digest || "N/A"}</div>
            </Box>
            <Box>
              <Box variant="awsui-key-label">Timestamp</Box>
              <div>{doc.timestamp ? new Date(doc.timestamp).toLocaleString() : "N/A"}</div>
            </Box>
            {/* <Box>
              <Box variant="awsui-key-label">User Data</Box>
              <div>{doc.user_data || "N/A"}</div>
            </Box> */}
            {/* <Box>fnonce
              <Box variant="awsui-key-label">Public Key</Box>
              <div style={{ wordBreak: "break-all", fontSize: "12px" }}>{doc.public_key || "N/A"}</div>
            </Box> */}
            <Box>
              <Box variant="awsui-key-label">Nonce</Box>
              <code style={{ fontSize: "12px", wordBreak: "break-all" }}>{doc.nonce || "N/A"}</code>
            </Box>
          </ColumnLayout>
        </Container>

        <ExpandableSection headerText="PCRs (Platform Configuration Registers)" defaultExpanded>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))", gap: "16px" }}>
            {Object.entries(doc.pcrs || {}).filter(([key]) => !['12', '13', '14', '15', '16', '17', '18', '19', '20', '21', '22', '23'].includes(key)).map(([key, value], index) => (
              <div
                key={key}
                style={{
                  animation: `slideIn 0.4s ease-out ${index * 0.1}s both`,
                  border: "1px solid #e9ebed",
                  borderRadius: "8px",
                  padding: "16px",
                  backgroundColor: "#fff"
                }}
              >
                <div style={{ display: "flex", alignItems: "center", gap: "8px", marginBottom: "12px" }}>
                  <strong>PCR {key}</strong>
                  <Popover
                    header={`PCR ${key}`}
                    content={pcrDescriptions[key] || "Platform Configuration Register"}
                    triggerType="custom"
                  >
                    <Icon name="status-info" variant="link" />
                  </Popover>
                </div>
                <code style={{ wordBreak: "break-all", fontSize: "13px" }}>
                  {value as string}
                </code>
              </div>
            ))}
          </div>
        </ExpandableSection>
        <ExpandableSection headerText="Certificate Chain" defaultExpanded>
          {doc.cabundle && doc.cabundle.length > 0 ? (
            <div style={{ display: "flex", flexDirection: "column" }}>
              <style>{`
                @keyframes slideIn {
                  from {
                    opacity: 0;
                    transform: translateY(20px);
                  }
                  to {
                    opacity: 1;
                    transform: translateY(0);
                  }
                }
                @keyframes chainGrow {
                  from {
                    height: 0;
                    opacity: 0;
                  }
                  to {
                    height: 32px;
                    opacity: 1;
                  }
                }
              `}</style>
              {decodedCerts.map((item: CertificateInfo, index: number, array: CertificateInfo[]) => (
                
                <div key={index}>
               
                  <div
                    style={{
                      animation: `slideIn 0.4s ease-out ${index * 0.15}s both`,
                      border: index === 0 ? "2px solid #d4af37" : "2px solid #0972d3",
                      borderRadius: "8px",
                      padding: "16px",
                      backgroundColor: "#fff",
                      position: "relative"
                    }}
                  >
                    <div style={{ display: "flex", alignItems: "center", gap: "8px", marginBottom: "12px" }}>
                      <Icon name="lock-private" />
                      
                      <h3 style={{ margin: 0 }}>{item.name}</h3>
                    </div>
                    <div style={{ display: "flex", flexDirection: "column", gap: "12px" }}>
                      <div>
                        <strong>Subject</strong>
                        <div><code style={{ fontSize: "12px" }}>{item.subject}</code></div>
                      </div>
                      <div>
                        <strong>Issuer</strong>
                        <div><code style={{ fontSize: "12px" }}>{item.issuer}</code></div>
                      </div>
                      <div>
                        <strong>Validity</strong>
                        <div>Not Before: {item.not_before}</div>
                        <div>Not After: {item.not_after}</div>
                      </div>
                      <div>
                        <strong>Signature</strong>
                        <div>
                          
                          {/* {item.extensions[index].name && <div>Key Usage: {item.key_usage}</div>} */}
                          {/* {item.extensions[index].name && <div>Basic Constraints: {item.basic_constraints}</div>} */}
                          {item.serialNumber}
                        </div>
                      </div>
                    </div>
                  </div>
                  {index < array.length - 1 && (
                    <div style={{ display: "flex", justifyContent: "center", position: "relative" }}>
                      <div style={{
                        width: "2px",
                        height: "32px",
                        background: "linear-gradient(180deg, #0972d3 0%, #0972d3 100%)",
                        animation: `chainGrow 0.3s ease-out ${index * 0.15 + 0.4}s both`,
                        position: "relative"
                      }}>
                        <div style={{
                          position: "absolute",
                          top: "50%",
                          left: "50%",
                          transform: "translate(-50%, -50%)",
                          backgroundColor: "#fff",
                          padding: "4px"
                        }}>
                          <Icon name="angle-down" />
                        </div>
                      </div>
                    </div>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <Box>No certificate chain available</Box>
          )}
        </ExpandableSection>
      </SpaceBetween>
    </Container>
    </>
  );
};

export default TPMInformation;