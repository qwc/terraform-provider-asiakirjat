terraform {
  required_providers {
    asiakirjat = {
      source = "qwc-open/asiakirjat"
    }
  }
}

# url and token can also come from ASIAKIRJAT_URL and ASIAKIRJAT_TOKEN.
provider "asiakirjat" {
  url   = "https://docs.example.com"
  token = var.asiakirjat_token
}

variable "asiakirjat_token" {
  type      = string
  sensitive = true
}
