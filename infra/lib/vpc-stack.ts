import * as cdk from 'aws-cdk-lib/core';
import { Construct } from 'constructs';
import * as ec2 from 'aws-cdk-lib/aws-ec2';
import * as route53 from 'aws-cdk-lib/aws-route53';
// import * as sqs from 'aws-cdk-lib/aws-sqs';


export interface VpcStackProps extends cdk.StackProps {
  consumerAccountId: string;
  builderAccountId: string;

}
export class VpcStack extends cdk.Stack {
  public readonly vpc: ec2.Vpc;
  constructor(scope: Construct, id: string, props?: VpcStackProps) {
    super(scope, id, props);


    // The code that defines your stack goes here

    // example resource
    // const queue = new sqs.Queue(this, 'InfraQueue', {
    //   visibilityTimeout: cdk.Duration.seconds(300)
    // });
    this.vpc = new ec2.Vpc(this, 'Vpc', {
      ipAddresses: ec2.IpAddresses.cidr('10.0.0.0/16')
    });
    if (this.account == props?.consumerAccountId) {
      const hostedZone = new route53.PrivateHostedZone(this, 'PrivateHostedZone', {
        zoneName: 'mymodel.any',
        vpc: this.vpc,
      });

      new route53.ARecord(this, 'ControlPlaneRecord', {
        zone: hostedZone,
        recordName: 'controlplane',
        target: route53.RecordTarget.fromIpAddresses('10.0.0.1'),
      });


      const consumerSg = new ec2.SecurityGroup(this, 'ConsumerSecurityGroup', {
        vpc: this.vpc,
        securityGroupName: 'consumer-sg',
        description: 'Allow TCP 8080 and 3001 ingress',
        allowAllOutbound: true,
      });
      const myIp = process.env.MY_IP;
      const ingressPeer = myIp ? ec2.Peer.ipv4(`${myIp}/32`) : ec2.Peer.anyIpv4();
      consumerSg.addIngressRule(ingressPeer, ec2.Port.tcp(8080), 'Allow TCP 8080');
      consumerSg.addIngressRule(ingressPeer, ec2.Port.tcp(3001), 'Allow TCP 3001');

      new cdk.CfnOutput(this, 'SecurityGroupIds', {
        value: consumerSg.securityGroupId,
        exportName: 'SECURITY-GROUP-IDS',
      });
    }
    new cdk.CfnOutput(this, 'VPC_ID', {
      value: this.vpc.vpcId,
      exportName: 'VPC-ID',
    });
    new cdk.CfnOutput(this, 'PublicSubnets', {
      value: this.vpc.selectSubnets({ subnetType: ec2.SubnetType.PUBLIC }).subnetIds.join(','),
      exportName: 'PUBLIC-SUBNET-IDS',
    });

  }
}
