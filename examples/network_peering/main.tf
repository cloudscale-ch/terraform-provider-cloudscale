# Set variables in a *.tfvars file, pass them via the CLI with
# -var="variable_name=value", or use TF_VAR_<variable_name>
# environment variables.
#
# The cloudscale API token can alternatively be provided through
# CLOUDSCALE_API_TOKEN. In this case, the cloudscale_api_token
# variable and provider configuration can be omitted.

variable "cloudscale_api_token" {}

terraform {
  required_providers {
    cloudscale = {
      source = "cloudscale-ch/cloudscale"
      // version = "~> x.y.z"
    }
  }
}

provider "cloudscale" {
  token = "${var.cloudscale_api_token}"
}

variable "zone" {
  type        = string
  description = "The zone in which the setup will be deployed. Currently rma1 and lpg1 are available."
  default     = "rma1"

  validation {
    condition     = contains(["rma1", "lpg1"], var.zone)
    error_message = "The zone must be rma1 or lpg1."
  }
}

variable "ssh_public_key" {
  type        = string
  description = "The public key used for accessing the servers via SSH."
}

variable "server_image_slug" {
  type        = string
  description = "The image used for the jump host and the servers a and b."
  default     = "ubuntu-24.04"
}

variable "server_image_username" {
  type        = string
  description = "The default username of the image which can be used for logging into a server."
  default     = "ubuntu"
}

locals {
  server_a_user_data = <<-EOT
    #cloud-config
write_files:
  - path: /etc/systemd/system/extra-route.service
    permissions: '0644'
    content: |
      [Unit]
      Description=Add static route to 10.0.20.0/24 via peering router
      After=network-online.target
      Wants=network-online.target

      [Service]
      Type=oneshot
      ExecStart=/sbin/ip route replace 10.0.20.0/24 via 10.0.10.1
      RemainAfterExit=yes

      [Install]
      WantedBy=multi-user.target
runcmd:
  - systemctl enable --now extra-route.service
  EOT
  server_b_user_data = <<-EOT
#cloud-config
write_files:
  - path: /etc/systemd/system/extra-route.service
    permissions: '0644'
    content: |
      [Unit]
      Description=Add static route to 10.0.10.0/24 via peering router
      After=network-online.target
      Wants=network-online.target

      [Service]
      Type=oneshot
      ExecStart=/sbin/ip route replace 10.0.10.0/24 via 10.0.20.1
      RemainAfterExit=yes

      [Install]
      WantedBy=multi-user.target
runcmd:
  - systemctl enable --now extra-route.service
  EOT
}

# Network A: 10.0.10.0/24
resource "cloudscale_network" "net_a" {
  name                    = "net-a"
  zone_slug               = var.zone
  auto_create_ipv4_subnet = false
  mtu                     = 1500
}

resource "cloudscale_subnet" "subnet_a" {
  network_uuid    = cloudscale_network.net_a.id
  cidr            = "10.0.10.0/24"
}

# Network B: 10.0.20.0/24
resource "cloudscale_network" "net_b" {
  name                    = "net-b"
  zone_slug               = var.zone
  auto_create_ipv4_subnet = false
  mtu                     = 1500
}

resource "cloudscale_subnet" "subnet_b" {
  network_uuid    = cloudscale_network.net_b.id
  cidr            = "10.0.20.0/24"
}

# Peering network: 10.0.100.0/24
resource "cloudscale_network" "net_peering" {
  name                    = "net-peering"
  zone_slug               = var.zone
  auto_create_ipv4_subnet = false
  mtu                     = 1500
}

resource "cloudscale_subnet" "subnet_peering" {
  network_uuid = cloudscale_network.net_peering.id
  cidr         = "10.0.100.0/24"
}

# Router A: connects net_a and peering network, provides internet gateway
resource "cloudscale_router" "router_a" {
  name             = "router-a"
  zone_slug        = var.zone
  internet_gateway = false
}

resource "cloudscale_interface" "router_a_net_a" {
  router_uuid  = cloudscale_router.router_a.id
  network_uuid = cloudscale_network.net_a.id

  addresses {
    subnet_uuid = cloudscale_subnet.subnet_a.id
    address     = "10.0.10.1"
  }
}

resource "cloudscale_interface" "router_a_peering" {
  router_uuid  = cloudscale_router.router_a.id
  network_uuid = cloudscale_network.net_peering.id

  addresses {
    subnet_uuid = cloudscale_subnet.subnet_peering.id
    address     = "10.0.100.10"
  }
}

# Router B: connects net_b and peering network, provides internet gateway
resource "cloudscale_router" "router_b" {
  name             = "router-b"
  zone_slug        = var.zone
  internet_gateway = false
}

resource "cloudscale_interface" "router_b_net_b" {
  router_uuid  = cloudscale_router.router_b.id
  network_uuid = cloudscale_network.net_b.id

  addresses {
    subnet_uuid = cloudscale_subnet.subnet_b.id
    address     = "10.0.20.1"
  }
}

resource "cloudscale_interface" "router_b_peering" {
  router_uuid  = cloudscale_router.router_b.id
  network_uuid = cloudscale_network.net_peering.id

  addresses {
    subnet_uuid = cloudscale_subnet.subnet_peering.id
    address     = "10.0.100.20"
  }
}

# Extra routes for peering: each router learns how to reach the other network
resource "cloudscale_router_extra_route" "router_a_to_net_b" {
  depends_on = [cloudscale_interface.router_a_peering]

  router_uuid = cloudscale_router.router_a.id
  destination = "10.0.20.0/24"
  next_hop    = "10.0.100.20"
}

resource "cloudscale_router_extra_route" "router_b_to_net_a" {
  depends_on = [cloudscale_interface.router_b_peering]

  router_uuid = cloudscale_router.router_b.id
  destination = "10.0.10.0/24"
  next_hop    = "10.0.100.10"
}

# Server A on net_a
resource "cloudscale_server" "server_a" {
  name           = "server-a"
  zone_slug      = var.zone
  flavor_slug    = "flex-4-1"
  image_slug     = var.server_image_slug
  volume_size_gb = 10
  depends_on = [cloudscale_subnet.subnet_a]

  interfaces {
    type         = "private"
    network_uuid = cloudscale_network.net_a.id

    addresses {
      subnet_uuid = cloudscale_subnet.subnet_a.id
      address     = "10.0.10.50"
    }
  }

  user_data                 = local.server_a_user_data
  ssh_keys                  = [var.ssh_public_key]
  allow_stopping_for_update = true
}

# Server B on net_b
resource "cloudscale_server" "server_b" {
  name           = "server-b"
  zone_slug      = var.zone
  flavor_slug    = "flex-4-1"
  image_slug     = var.server_image_slug
  volume_size_gb = 10

  interfaces {
    type         = "private"
    network_uuid = cloudscale_network.net_b.id

    addresses {
      subnet_uuid = cloudscale_subnet.subnet_b.id
      address     = "10.0.20.50"
    }
  }

  user_data                 = local.server_b_user_data
  ssh_keys                  = [var.ssh_public_key]
  allow_stopping_for_update = true
}

# Jump host: public interface + private interfaces on both networks.
# It can reach net_a and net_b directly, so no extra routes are needed.
resource "cloudscale_server" "jump_host" {
  name           = "jump-host"
  zone_slug      = var.zone
  flavor_slug    = "flex-4-1"
  image_slug     = var.server_image_slug
  volume_size_gb = 10
  depends_on = [cloudscale_subnet.subnet_a, cloudscale_subnet.subnet_b]

  interfaces {
    type         = "private"
    network_uuid = cloudscale_network.net_a.id

    addresses {
      subnet_uuid = cloudscale_subnet.subnet_a.id
    }
  }

  interfaces {
    type         = "private"
    network_uuid = cloudscale_network.net_b.id

    addresses {
      subnet_uuid = cloudscale_subnet.subnet_b.id
    }
  }

  interfaces {
    type = "public"
  }

  ssh_keys                  = [var.ssh_public_key]
  allow_stopping_for_update = true
}

# Output: jump host public IP for SSH access
output "jump_host_public_ipv4" {
  value = cloudscale_server.jump_host.public_ipv4_address
}

# Output: server private IPs (for SSH via jump host)
output "server_a_private_address" {
  value = cloudscale_server.server_a.interfaces[0].addresses[0].address
}

output "server_b_private_address" {
  value = cloudscale_server.server_b.interfaces[0].addresses[0].address
}

# Output: SSH command to connect directly to server a or b via jump host
output "server_a_ssh_via_jump_host" {
  value       = "ssh -J ${var.server_image_username}@${cloudscale_server.jump_host.public_ipv4_address} ${var.server_image_username}@${cloudscale_server.server_a.interfaces[0].addresses[0].address}"
}

output "server_b_ssh_via_jump_host" {
  value       = "ssh -J ${var.server_image_username}@${cloudscale_server.jump_host.public_ipv4_address} ${var.server_image_username}@${cloudscale_server.server_b.interfaces[0].addresses[0].address}"
}