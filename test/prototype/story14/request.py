#!/usr/bin/env python3
"""Create-only private acceptance request; library/provider own population."""
import argparse
import json
import subprocess


def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--name',required=True)
    parser.add_argument('--credential',choices=['explicit','default'],required=True)
    args=parser.parse_args()
    spec=dict(image='quay.io/raffaelespazzoli/bootc-populator-private-story14@sha256:2e897a67e6abe2d5084e864968d174e535e487b5baa0c028795949aaa9aa8606')
    if args.credential=='explicit':spec['pullSecretRef']=dict(name='story14-source-auth')
    meta=dict(name=args.name,namespace='bootc-volume-upload-test',labels={'bootc-volume-populator.redhat-cop.com/story14':'acceptance'})
    objects=[dict(apiVersion='bootc-volume-populator.redhat-cop.com/v1alpha1',kind='BootcImage',metadata=meta,spec=spec),
             dict(apiVersion='v1',kind='PersistentVolumeClaim',metadata=meta,spec=dict(storageClassName='ontap-san',volumeMode='Block',accessModes=['ReadWriteOnce'],resources=dict(requests=dict(storage='20Gi')),dataSourceRef=dict(apiGroup='bootc-volume-populator.redhat-cop.com',kind='BootcImage',name=args.name)))]
    for obj in objects:
        subprocess.run(['oc','--context','etl7','--request-timeout=30s','create','-f','-'],input=json.dumps(obj).encode(),check=True,timeout=40)


if __name__=='__main__':main()
