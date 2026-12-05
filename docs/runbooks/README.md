# Runbooks

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

What to do when something specific happens in production. Deploys, rollbacks and cluster bootstrap
are in [`deploy/README.md`](../../deploy/README.md), and load tests in
[`deploy/load/README.md`](../../deploy/load/README.md). The Hostinger VPS is a
single-machine cloud until that Kubernetes path is used.

| Runbook | When |
|---|---|
| [Device enrollment](device-enrollment.md) | Registering units at the factory; switching to allow-list enrollment; a screen refused with 4401 |
| [CM5 provisioning](cm5-provisioning.md) | Official-board bring-up, security evidence, independent rescue and factory dry-run records before OTP |
| [Player and mobile acceptance](player-fluidity.md) | Native navigation/reconnect checks and reproducible Pi 3/CM5 input/frame measurements |
| [Clone suspected](device-clone-suspected.md) | `nexiq_device_clone_suspected_total` rises, or a screen shows "Possible clone" |
| [Play event partitions](play-event-partitions.md) | Plays missing from reports; partition upkeep; retention |
| [Screen setup](device-setup.md) | A customer can't get a screen onto their Wi-Fi or into their organization |
| [Media processing](media-processing.md) | Media stuck uploading or processing, media that failed, screens not showing new media |
| [Storage quota](storage-quota.md) | An organization's library is full; raising an allowance |
| [Billing](billing.md) | Setting up Stripe and signup; a subscription not syncing; dunning; manual plans; changing prices |
| [OS updates](ota.md) | Publishing a release and rolling it out; a rollout halted; a screen not updating; updating from the phone |
| [Mobile releases](mobile-release.md) | Setting up EAS and the stores; cutting a release; publishing, promoting and rolling back updates; retiring an old version; moving to SDK 58 final |
| [Alerts](alerts.md) | Any alert from the chart (each alert links its section); the SLOs; the status page |
| [Disaster recovery](disaster-recovery.md) | Data corrupted or lost; a region down; an organization deleted by mistake; the monthly restore drill |
| [Hostinger KVM 2](hostinger-kvm2.md) | A 2 vCPU / 8 GB / 100 GB VPS running the cloud (not Kubernetes) |
| [Docker and OS images](docker-and-os-images.md) | Backing up the Buildroot container; what to delete after a Docker purge |
| [Key ceremony](key-ceremony.md) | Making the update root, the bundle signer and the boot keys, once; renewing the CRL; a lost or compromised key |
| [Hardware acceptance](hardware-acceptance.md) | Boot time, power cuts, watchdogs, the secure element, verified boot and OTP on sacrificial units, the long run |
