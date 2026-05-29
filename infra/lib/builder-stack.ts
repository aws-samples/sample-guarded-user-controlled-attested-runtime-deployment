import * as cdk from 'aws-cdk-lib/core';
import { Construct } from 'constructs';
import * as ec2 from 'aws-cdk-lib/aws-ec2';
import * as s3 from 'aws-cdk-lib/aws-s3';
import * as iam from 'aws-cdk-lib/aws-iam';
import * as kms from 'aws-cdk-lib/aws-kms';
import * as logs from 'aws-cdk-lib/aws-logs';


export interface BuilderStackProps extends cdk.StackProps {
    consumerAccountId: string;
    builderAccountId: string;
    vpc: ec2.IVpc;
}

export class BuilderStack extends cdk.Stack {
    public readonly encryptionKey: kms.Key;
    constructor(scope: Construct, id: string, props: BuilderStackProps) {
        super(scope, id, props);

        const bucket = new s3.Bucket(this, 'NitroTpmBucket', {
            bucketName: `nitrotpm-cross-account-${props.builderAccountId}`,
            encryption: s3.BucketEncryption.S3_MANAGED,
            autoDeleteObjects: true,
            removalPolicy: cdk.RemovalPolicy.DESTROY
        });
        bucket.addToResourcePolicy(new iam.PolicyStatement({
            effect: iam.Effect.ALLOW,
            principals: [new iam.ArnPrincipal(`arn:aws:iam::${props.consumerAccountId}:role/Guardian-Consumer`)],
            actions: ['s3:GetObject', 's3:ListBucket'],
            resources: [bucket.bucketArn, `${bucket.bucketArn}/*`],
        }));
        const builderRole = new iam.Role(this, 'GuardianBuilderRole', {
            roleName: 'Guardian-Builder',
            assumedBy: new iam.ServicePrincipal('ec2.amazonaws.com'),
            managedPolicies: [
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonS3FullAccess'),
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonSSMManagedInstanceCore'),
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonEC2FullAccess'),
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonRoute53FullAccess'),
            ],
            inlinePolicies: {
                EBSFullAccess: new iam.PolicyDocument({
                    statements: [
                        new iam.PolicyStatement({
                            effect: iam.Effect.ALLOW,
                            actions: ['ebs:*'],
                            resources: ['*'],
                        }),
                    ],
                }),
            },
        });

        this.encryptionKey = new kms.Key(this, 'ModelEncryptionKey', {
            description: 'Model encryption key for Nitro TPM attestation',
            enableKeyRotation: true,
            alias: 'GuardianEncryptionKey',
            admins: [new iam.AccountRootPrincipal()],
            removalPolicy: cdk.RemovalPolicy.DESTROY
        });

        this.encryptionKey.addToResourcePolicy(new iam.PolicyStatement({
            sid: 'GuardianInstanceRole',
            effect: iam.Effect.ALLOW,
            principals: [builderRole],
            actions: ['kms:Decrypt', 'kms:GenerateDataKey'],
            resources: ['*'],
        }));

        this.encryptionKey.addToResourcePolicy(new iam.PolicyStatement({
            sid: 'GuardianConsumer',
            effect: iam.Effect.ALLOW,
            principals: [new iam.ArnPrincipal(`arn:aws:iam::${props.consumerAccountId}:role/Guardian-Consumer`)],
            actions: ['kms:Decrypt'],
            resources: ['*'],
            conditions: {
                StringEqualsIgnoreCase: {
                    'kms:RecipientAttestation:NitroTPMPCR4': "TEMP_KEY_12345678910",
                    'kms:RecipientAttestation:NitroTPMPCR7': "TEMP_KEY_12345678910"
                },
            },
        }));


        const deepLearningAmi = ec2.MachineImage.fromSsmParameter(
            '/aws/service/deeplearning/ami/x86_64/base-oss-nvidia-driver-gpu-amazon-linux-2023/latest/ami-id'
        );

        const securityGroup = new ec2.SecurityGroup(this, 'GuardianBuilderSecurityGroup', {
            vpc: props.vpc,
            description: 'Allow TCP 3000 and 8090 ingress',
            allowAllOutbound: true,
        });
        const myIp = process.env.MY_IP;
        const ingressPeer = myIp ? ec2.Peer.ipv4(`${myIp}/32`) : ec2.Peer.anyIpv4();
        securityGroup.addIngressRule(ingressPeer, ec2.Port.tcp(3000), 'Allow TCP 3000');
        securityGroup.addIngressRule(ingressPeer, ec2.Port.tcp(8090), 'Allow TCP 8090');

        const instance = new ec2.Instance(this, 'BuilderInstance', {
            vpc: props.vpc,
            vpcSubnets: { subnetType: ec2.SubnetType.PUBLIC },
            associatePublicIpAddress: true,
            instanceName: 'GuardianBuilderInstance',
            instanceType: ec2.InstanceType.of(ec2.InstanceClass.G5, ec2.InstanceSize.XLARGE8),
            machineImage: deepLearningAmi,
            role: builderRole,
            blockDevices: [{
                deviceName: '/dev/xvda',
                volume: ec2.BlockDeviceVolume.ebs(200, {
                    volumeType: ec2.EbsDeviceVolumeType.GP3,
                }),
            }],
            securityGroup: securityGroup,
            instanceMetadataTags: true,
            httpPutResponseHopLimit: 2,
            httpTokens: ec2.HttpTokens.REQUIRED,
            init: ec2.CloudFormationInit.fromElements(
                ec2.InitCommand.shellCommand('dnf update -y'),
                ec2.InitCommand.shellCommand('dnf remove -y docker docker-client docker-client-latest docker-common docker-latest docker-latest-logrotate docker-logrotate docker-engine && dnf -y install dnf-plugins-core && dnf config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo'),
                ec2.InitCommand.shellCommand('sed -i "s|\\$releasever|9|g" /etc/yum.repos.d/docker-ce.repo'),
                ec2.InitCommand.shellCommand('dnf makecache && sleep 8 && dnf -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin && systemctl enable --now docker'),
                ec2.InitCommand.shellCommand('dnf install -y python3 python3-pip git pv cargo rust aws-nitro-tpm-tools erofs-utils veritysetup qemu-img aws-nitro-tpm-tools openssl cryptsetup amazon-ssm-agent'),
                ec2.InitCommand.shellCommand('usermod -aG docker ec2-user'),
                ec2.InitCommand.shellCommand('useradd -m ssm-user -s /bin/sh && passwd --delete ssm-user && echo "ssm-user ALL=(ALL) NOPASSWD:ALL" | tee -a /etc/sudoers.d/ssm-agent-users;'),
                ec2.InitCommand.shellCommand('usermod -aG docker ssm-user'),
                ec2.InitCommand.shellCommand('pip3 install kiwi huggingface_hub[cli]'),
                ec2.InitCommand.shellCommand('cargo install --locked coldsnap --root /usr/local'),
            ),
            initOptions: {
                timeout: cdk.Duration.minutes(20),
            },
        });
        const cloudwatchRole = new iam.Role(this, 'GuardianCloudwatchRole', {
            roleName: 'NitroTPM-Cloudwatch',
            assumedBy: new iam.ArnPrincipal(`arn:aws:iam::${props.consumerAccountId}:role/Guardian-Consumer`),
            inlinePolicies: {
                CloudwatchLogs: new iam.PolicyDocument({
                    statements: [
                        new iam.PolicyStatement({
                            sid: 'CloudwatchLogs',
                            effect: iam.Effect.ALLOW,
                            actions: ['logs:CreateLogStream', 'logs:PutLogEvents'],
                            resources: [`arn:aws:logs:*:*:log-group:/aws/ec2/companyA:log-stream:*`],
                        }),
                    ],
                }),
            },
        });



        new cdk.CfnOutput(this, 'InstanceId', {
            value: instance.instanceId,
            exportName: 'BUILDER-INSTANCE-ID',
        });
        new cdk.CfnOutput(this, 'BucketName', {
            value: bucket.bucketName,
            exportName: 'NITROTPM-BUCKET-NAME',
        });
        new cdk.CfnOutput(this, 'EncryptionKeyArn', {
            value: this.encryptionKey.keyArn,
            exportName: 'ENCRYPT-KEY-ARN',
        });

        new logs.LogGroup(this, 'CompanyALogGroup', {
            logGroupName: '/aws/ec2/companyA',
            removalPolicy: cdk.RemovalPolicy.DESTROY,
        });
    }
}