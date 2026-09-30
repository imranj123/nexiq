# Runbooks

What to do when something specific happens in production. Deploys, rollbacks and cluster bootstrap
are in [`deploy/README.md`](../../deploy/README.md), and load tests in
[`deploy/load/README.md`](../../deploy/load/README.md).

| Runbook | When |
|---|---|
| [Device enrollment](device-enrollment.md) | Registering units at the factory; switching to allow-list enrollment; a screen refused with 4401 |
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
