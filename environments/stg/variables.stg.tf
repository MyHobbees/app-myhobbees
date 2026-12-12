variable "aws_access_key" {
  type = string
}

variable "aws_secret_key" {
  type = string
}

variable "aws_app_region" {
  default = "eu-west-3"
}

variable "app" {
  default = "myhobbees"
}

variable "env" {
  default = "stg"
}

variable "cdn_price_class" {
  default = "PriceClass_100"
}

variable "asset_endpoint" {
  default = "https://d21jy08alsmk2z.cloudfront.net"
}

variable "back_office_endpoint" {
  default = "https://d2w680tajopann.cloudfront.net"
}

variable "back_office_domain" {
  default = "back-office-stg.myhobbees.fr"
}

variable "app_domain" {
  default = "app-stg.myhobbees.fr"
}

variable "app_endpoint" {
  default = "https://app-stg.myhobbees.fr"
}

variable "shop_endpoint" {
  default = "https://shop.myhobbees.com"
}

variable "db_password" {
  type      = string
  sensitive = true
  default   = ""
}

variable "db_username" {
  default = "myhobbees"
}

variable "db_host" {
  default = "myhobbees-stg-database.crqio8s068o9.eu-west-3.rds.amazonaws.com"
}

variable "db_port" {
  default = 5432
}

variable "db_engine_version" {
  default = "18.3"
}

variable "db_instance_class" {
  default = "db.t4g.micro"
}

variable "db_allocated_storage" {
  default = 20
}

variable "db_allowed_cidrs" {
  type    = list(string)
  default = ["0.0.0.0/0"]
}

variable "db_backup_retention" {
  default = 0
}

variable "db_deletion_protection" {
  default = false
}

variable "db_app_username" {
  # Must match the role infrastructure/scripts/migrate.py::ensure_app_user
  # actually creates ("{APP_NAME}_app"), not the RDS master username
  # (var.db_username) — they used to share the same literal default, so the
  # Lambda silently authenticated as the master role with the app
  # password and failed (SQLSTATE 28P01) as soon as the two secrets diverged.
  default = "myhobbees_app"
}

variable "db_app_password" {
  type      = string
  sensitive = true
  default   = ""
}

variable "jwt_secret" {
  type      = string
  sensitive = true
  default   = ""
}

variable "admin_email" {
  type    = string
  default = ""
}

variable "admin_password_hash" {
  type      = string
  sensitive = true
  default   = ""
}

variable "stripe_secret_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "stripe_webhook_secret" {
  type      = string
  sensitive = true
  default   = ""
}

variable "stripe_publishable_key" {
  type    = string
  default = ""
}

variable "boxtal_access_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "boxtal_secret_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "boxtal_env" {
  type    = string
  default = ""
}

variable "boxtal_offer_code" {
  type    = string
  default = ""
}

variable "boxtal_from_address" {
  type    = string
  default = ""
}

variable "boxtal_parcel" {
  type    = string
  default = ""
}

variable "boxtal_auto_label" {
  type    = string
  default = ""
}

variable "boxtal_webhook_secret" {
  type      = string
  default   = ""
  sensitive = true
}

variable "mail_enabled" {
  type    = bool
  default = false
}

variable "mail_from" {
  type    = string
  default = ""
}

variable "mail_reply_to" {
  type    = string
  default = ""
}

variable "credential_share_secret" {
  type      = string
  sensitive = true
  default   = ""
}

variable "posthog_personal_api_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "posthog_project_id" {
  type    = string
  default = ""
}

variable "webpush_vapid_public_key" {
  type    = string
  default = ""
}

variable "webpush_vapid_private_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "jobs_secret" {
  type      = string
  sensitive = true
  default   = ""
}

variable "posthog_host" {
  default = "https://eu.posthog.com"
}

variable "www_shop_base_url" {
  default = "https://my-hobbees-shop-git-dev-dimitri-zindovics-projects.vercel.app"
}

variable "www_app_base_url" {
  default = "https://app-stg.myhobbees.fr"
}

variable "api_url" {
  default = "https://mt14l1sls6.execute-api.eu-west-3.amazonaws.com"
}

variable "github_actions_token" {
  type      = string
  sensitive = true
  default   = ""
}

variable "media_video_cdn_domain" {
  type    = string
  default = "d1dxyd3mk4fti5.cloudfront.net"
}

variable "media_image_cdn_domain" {
  type    = string
  default = "d16t5ngnwu161t.cloudfront.net"
}

variable "cloudfront_video_key_id" {
  type    = string
  default = ""
}

variable "cloudfront_video_private_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "cloudfront_video_public_key" {
  type      = string
  sensitive = true
  default   = ""
}
