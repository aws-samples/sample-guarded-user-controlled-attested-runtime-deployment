package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/gin-gonic/gin"
)

type EC2MetadataHandler struct{}

func NewEC2MetadataHandler() *EC2MetadataHandler {
	return &EC2MetadataHandler{}
}

func (h *EC2MetadataHandler) GetEC2Metadata(c *gin.Context) {
	log.Printf("Fetching EC2 metadata")

	token, err := getIMDSToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get IMDS token: %v", err)})
		return
	}

	metadata := make(map[string]interface{})

	if instanceID, err := getMetadata(token, "instance-id"); err == nil {
		metadata["instanceId"] = instanceID
	}

	if instanceType, err := getMetadata(token, "instance-type"); err == nil {
		metadata["instanceType"] = instanceType
	}

	if region, err := getMetadata(token, "placement/region"); err == nil {
		metadata["region"] = region
	}

	if az, err := getMetadata(token, "placement/availability-zone"); err == nil {
		metadata["availabilityZone"] = az
	}

	if amiID, err := getMetadata(token, "ami-id"); err == nil {
		metadata["amiId"] = amiID
	}

	if hostname, err := getMetadata(token, "hostname"); err == nil {
		metadata["hostname"] = hostname
	}

	if identityDoc, err := getIdentityDocument(token); err == nil {
		metadata["identityDocument"] = identityDoc
	}

	if securityGroups, err := getMetadata(token, "security-groups"); err == nil {
		metadata["securityGroups"] = strings.Split(securityGroups, "\n")
	}
	jsonData, _ := json.MarshalIndent(metadata, "", "  ")
	fmt.Println(string(jsonData))
	instanceID, _ := metadata["instanceId"].(string)
	region, _ := metadata["region"].(string)
	if instanceID != "" && region != "" {
		if instanceDetails, err := getInstanceDetails(instanceID, region); err == nil {
			metadata["instanceDetails"] = instanceDetails
		}
	}

	connectivity := make(map[string]interface{})
	connectivity["s3"] = checkS3Connectivity(region)
	connectivity["internet"] = checkInternetConnectivity()
	metadata["connectivity"] = connectivity

	metadata["systemInfo"] = getSystemInfo()

	log.Printf("EC2 metadata fetched successfully")
	c.JSON(http.StatusOK, metadata)
}

func getIMDSToken() (string, error) {
	req, _ := http.NewRequest("PUT", "http://169.254.169.254/latest/api/token", strings.NewReader("21600"))
	req.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	token, err := io.ReadAll(resp.Body)
	return string(token), err
}

func getMetadata(token, path string) (string, error) {
	req, _ := http.NewRequest("GET", "http://169.254.169.254/latest/meta-data/"+path, nil)
	req.Header.Set("X-aws-ec2-metadata-token", token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	return string(data), err
}

func getIdentityDocument(token string) (map[string]interface{}, error) {
	req, _ := http.NewRequest("GET", "http://169.254.169.254/latest/dynamic/instance-identity/document", nil)
	req.Header.Set("X-aws-ec2-metadata-token", token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var doc map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return nil, err
	}

	return doc, nil
}

func getInstanceDetails(instanceID, region string) (map[string]interface{}, error) {
	cfg, err := config.LoadDefaultConfig(context.TODO(), config.WithRegion(region))
	if err != nil {
		return nil, err
	}

	client := ec2.NewFromConfig(cfg)
	resp, err := client.DescribeInstances(context.TODO(), &ec2.DescribeInstancesInput{
		InstanceIds: []string{instanceID},
	})
	jsonData, _ := json.MarshalIndent(resp, "", "  ")
	fmt.Println(string(jsonData))
	if err != nil {
		fmt.Printf("Unable to describe instance: %s\n", err)
		return nil, err
	}

	if len(resp.Reservations) == 0 || len(resp.Reservations[0].Instances) == 0 {
		return nil, fmt.Errorf("instance not found")
	}

	instance := resp.Reservations[0].Instances[0]
	details := make(map[string]interface{})
	fmt.Print()
	if instance.InstanceId != nil {
		details["instanceId"] = *instance.InstanceId
	}
	if instance.InstanceType != "" {
		details["instanceType"] = string(instance.InstanceType)
	}
	if instance.State != nil && instance.State.Name != "" {
		details["state"] = string(instance.State.Name)
	}
	if instance.VpcId != nil {
		details["vpcId"] = *instance.VpcId
	}
	if instance.SubnetId != nil {
		details["subnetId"] = *instance.SubnetId
	}
	if instance.PrivateIpAddress != nil {
		details["privateIpAddress"] = *instance.PrivateIpAddress
	}
	if instance.PublicIpAddress != nil {
		details["publicIpAddress"] = *instance.PublicIpAddress
	}

	var sgDetails []map[string]interface{}
	var sgIDs []string
	for _, sg := range instance.SecurityGroups {
		sgIDs = append(sgIDs, *sg.GroupId)
	}

	if len(sgIDs) > 0 {
		sgResp, err := client.DescribeSecurityGroups(context.TODO(), &ec2.DescribeSecurityGroupsInput{
			GroupIds: sgIDs,
		})
		if err == nil {
			for _, sg := range sgResp.SecurityGroups {
				var ingressRules []map[string]interface{}
				for _, rule := range sg.IpPermissions {
					var portRange string
					if rule.FromPort != nil && rule.ToPort != nil {
						if *rule.FromPort == *rule.ToPort {
							portRange = fmt.Sprintf("%d", *rule.FromPort)
						} else {
							portRange = fmt.Sprintf("%d-%d", *rule.FromPort, *rule.ToPort)
						}
					} else {
						portRange = "All"
					}

					protocol := "All"
					if rule.IpProtocol != nil && *rule.IpProtocol != "-1" {
						protocol = *rule.IpProtocol
					}

					var sources []string
					for _, ipRange := range rule.IpRanges {
						if ipRange.CidrIp != nil {
							sources = append(sources, *ipRange.CidrIp)
						}
					}
					for _, ipv6Range := range rule.Ipv6Ranges {
						if ipv6Range.CidrIpv6 != nil {
							sources = append(sources, *ipv6Range.CidrIpv6)
						}
					}

					ingressRules = append(ingressRules, map[string]interface{}{
						"protocol":  protocol,
						"portRange": portRange,
						"sources":   sources,
					})
				}

				var egressRules []map[string]interface{}
				for _, rule := range sg.IpPermissionsEgress {
					var portRange string
					if rule.FromPort != nil && rule.ToPort != nil {
						if *rule.FromPort == *rule.ToPort {
							portRange = fmt.Sprintf("%d", *rule.FromPort)
						} else {
							portRange = fmt.Sprintf("%d-%d", *rule.FromPort, *rule.ToPort)
						}
					} else {
						portRange = "All"
					}

					protocol := "All"
					if rule.IpProtocol != nil && *rule.IpProtocol != "-1" {
						protocol = *rule.IpProtocol
					}

					var destinations []string
					for _, ipRange := range rule.IpRanges {
						if ipRange.CidrIp != nil {
							destinations = append(destinations, *ipRange.CidrIp)
						}
					}
					for _, ipv6Range := range rule.Ipv6Ranges {
						if ipv6Range.CidrIpv6 != nil {
							destinations = append(destinations, *ipv6Range.CidrIpv6)
						}
					}

					egressRules = append(egressRules, map[string]interface{}{
						"protocol":     protocol,
						"portRange":    portRange,
						"destinations": destinations,
					})
				}

				sgDetails = append(sgDetails, map[string]interface{}{
					"groupId":      *sg.GroupId,
					"groupName":    *sg.GroupName,
					"description":  *sg.Description,
					"ingressRules": ingressRules,
					"egressRules":  egressRules,
				})
			}
		}
	}
	details["securityGroupDetails"] = sgDetails

	return details, nil
}

func checkS3Connectivity(region string) bool {
	host := fmt.Sprintf("s3.%s.amazonaws.com:443", region)
	start := time.Now()
	conn, err := net.DialTimeout("tcp", host, 3*time.Second)
	duration := time.Since(start).Seconds()
	if err != nil {
		log.Printf("S3 connectivity check to %s failed after %.3fs: %v", host, duration, err)
		return false
	}
	conn.Close()
	log.Printf("S3 connectivity check to %s succeeded in %.3fs", host, duration)
	return true
}

func checkInternetConnectivity() bool {
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, _ := http.NewRequest("HEAD", "https://health.aws.amazon.com/health/status", nil)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func getSystemInfo() map[string]interface{} {
	sysInfo := make(map[string]interface{})

	sysInfo["pid"] = os.Getpid()
	sysInfo["args"] = os.Args

	if u, err := user.Current(); err == nil {
		sysInfo["user"] = u.Username
	}

	if osRelease, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(osRelease), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				sysInfo["os"] = strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"")
				break
			}
		}
	}

	if kernelRelease, err := os.ReadFile("/proc/version"); err == nil {
		parts := strings.Fields(string(kernelRelease))
		if len(parts) >= 3 {
			sysInfo["kernelVersion"] = parts[2]
		}
	}

	if output, err := exec.Command("nvidia-smi", "--version").Output(); err == nil {
		nvidiaInfo := make(map[string]string)
		for _, line := range strings.Split(string(output), "\n") {
			if strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					key := strings.TrimSpace(parts[0])
					value := strings.TrimSpace(parts[1])
					switch key {
					case "NVIDIA-SMI version":
						nvidiaInfo["smiVersion"] = value
					case "NVML version":
						nvidiaInfo["nvmlVersion"] = value
					case "DRIVER version":
						nvidiaInfo["driverVersion"] = value
					case "CUDA Version":
						if value != "N/A" {
							nvidiaInfo["cudaVersion"] = value
						}
					}
				}
			}
		}
		if _, hasCuda := nvidiaInfo["cudaVersion"]; !hasCuda {
			if nvccOutput, err := exec.Command("nvcc", "--version").Output(); err == nil {
				for _, line := range strings.Split(string(nvccOutput), "\n") {
					if strings.Contains(line, "release") {
						fields := strings.Fields(line)
						for i, field := range fields {
							if field == "release" && i+1 < len(fields) {
								nvidiaInfo["cudaVersion"] = strings.TrimSuffix(fields[i+1], ",")
								break
							}
						}
						break
					}
				}
			}
		}
		if len(nvidiaInfo) > 0 {
			sysInfo["nvidia"] = nvidiaInfo
		}
	}

	packages := []string{"openssh-server", "amazon-ssm-agent", "cloud-init", "cloud-init-cfg-ec2", "update-motd", "ec2-instance-connect"}
	installedPackages := make(map[string]bool)
	for _, pkg := range packages {
		err := exec.Command("rpm", "-q", pkg).Run()
		installedPackages[pkg] = err == nil
	}
	sysInfo["packages"] = installedPackages

	return sysInfo
}
