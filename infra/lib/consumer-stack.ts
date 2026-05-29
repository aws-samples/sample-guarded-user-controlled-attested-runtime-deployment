import * as cdk from 'aws-cdk-lib/core';
import { Construct } from 'constructs';
import * as kms from 'aws-cdk-lib/aws-kms';
import * as iam from 'aws-cdk-lib/aws-iam';
import * as ec2 from 'aws-cdk-lib/aws-ec2';

export interface ConsumerStackProps extends cdk.StackProps {
    consumerAccountId: string;
    builderAccountId: string;
    vpc: ec2.IVpc;
}

export class ConsumerStack extends cdk.Stack {
    public readonly encryptionKey: kms.Key;

    constructor(scope: Construct, id: string, props: ConsumerStackProps) {
        super(scope, id, props);

        const consumerRole = new iam.Role(this, 'GuardianConsumerRole', {
            roleName: 'Guardian-Consumer',
            assumedBy: new iam.ServicePrincipal('ec2.amazonaws.com'),
            managedPolicies: [
                iam.ManagedPolicy.fromAwsManagedPolicyName('ReadOnlyAccess'),
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonS3FullAccess'),
                iam.ManagedPolicy.fromAwsManagedPolicyName('AmazonSSMManagedInstanceCore'),
            ],
            inlinePolicies: {
                AssumeCloudwatchRole: new iam.PolicyDocument({
                    statements: [
                        new iam.PolicyStatement({
                            effect: iam.Effect.ALLOW,
                            actions: ['sts:AssumeRole'],
                            resources: [`arn:aws:iam::${props.builderAccountId}:role/NitroTPM-Cloudwatch`],
                        }),
                    ],
                }),
                KMSDecrypt: new iam.PolicyDocument({
                    statements: [
                        new iam.PolicyStatement({
                            effect: iam.Effect.ALLOW,
                            actions: ['kms:Decrypt'],
                            resources: ['*'],
                        }),
                    ],
                }),
            },
        });

        new iam.InstanceProfile(this, 'GuardianConsumer', {
            instanceProfileName: 'Guardian-Consumer',
            role: consumerRole,
        });





    }
}
