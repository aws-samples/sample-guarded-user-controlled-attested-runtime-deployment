#!/usr/bin/env node
import * as dotenv from 'dotenv';
import * as path from 'path';
dotenv.config({ path: path.resolve(__dirname, '../../.env') });
import * as cdk from 'aws-cdk-lib/core';
import { VpcStack } from '../lib/vpc-stack';
import { ConsumerStack } from '../lib/consumer-stack';
import { BuilderStack } from '../lib/builder-stack';
const app = new cdk.App();

const MODEL_BUILDER_ACCOUND_ID = process.env.MODEL_BUILDER_ACCOUNDID || 'BUILDER123456789012';
const MODEL_CONSUMER_ACCOUND_ID = process.env.MODEL_CONSUMER_ACCOUNTID || 'CONSUMER123456789012';



const MB_VPC = new VpcStack(app, 'ModelBuilderVpcStack', {
    builderAccountId: MODEL_BUILDER_ACCOUND_ID,
    consumerAccountId: MODEL_CONSUMER_ACCOUND_ID,
    env: {
        account: MODEL_BUILDER_ACCOUND_ID,
        region: 'us-east-1',
    }
});
const MC_VPC = new VpcStack(app, 'ModelConsumerVpcStack', {
    builderAccountId: MODEL_BUILDER_ACCOUND_ID,
    consumerAccountId: MODEL_CONSUMER_ACCOUND_ID,
    env: {
        account: MODEL_CONSUMER_ACCOUND_ID,
        region: 'us-east-1',
    }
});

const MB_STACK = new BuilderStack(app, 'ModelBuilderStack', {
    builderAccountId: MODEL_BUILDER_ACCOUND_ID,
    consumerAccountId: MODEL_CONSUMER_ACCOUND_ID,
    vpc: MB_VPC.vpc,
    env: {
        account: MODEL_BUILDER_ACCOUND_ID,
        region: 'us-east-1'
    }
});
const MC_STACK = new ConsumerStack(app, 'ModelConsumerStack', {
    builderAccountId: MODEL_BUILDER_ACCOUND_ID,
    consumerAccountId: MODEL_CONSUMER_ACCOUND_ID,
    vpc: MC_VPC.vpc,
    env: {
        account: MODEL_CONSUMER_ACCOUND_ID,
        region: 'us-east-1',
    },
})

