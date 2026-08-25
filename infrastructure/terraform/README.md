# Low-cost infrastructure baseline

This directory describes a provider-neutral single-VPS baseline rather than creating chargeable cloud resources automatically. Select a provider, review current pricing and regional data requirements, then supply the existing host through the `host` variable. Terraform records deployment metadata; it does not purchase a server, modify DNS, or open a firewall.

Production minimums are one supported Linux VPS, encrypted persistent storage, off-host encrypted backups, a static IP, DNS, TLS termination, a host firewall, security updates, monitoring, and restricted administrative access. PostgreSQL, Redis, metrics, storage, AI, API, worker, and web containers remain private behind Nginx.

```bash
terraform init
terraform fmt -check
terraform validate
terraform plan -var-file=production.tfvars
```

Copy `terraform.tfvars.example` to an ignored `production.tfvars`. Do not put SSH private keys, application secrets, or provider credentials in Terraform variables/state. Store state in an encrypted access-controlled backend before team use.

Future migration can introduce a load balancer, container platform, managed PostgreSQL/Redis, object storage, CDN, managed secrets, and centralized monitoring as described in [Architecture](../../docs/architecture.md#future-scaling-strategy).
