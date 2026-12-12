#######################################################
################# SES sending domains ##################
#######################################################

# Verifies both sending domains in SES. DKIM/SPF are DNS-only (OVH, not
# Route53 — no OVH Terraform provider in this repo, same as the back-office
# custom domain's ACM validation in fronts/acm.tf): this resource only
# generates the tokens/records a human must post at OVH, it cannot post
# them itself. Moving the account out of the SES sandbox for prd is a
# manual AWS Support request (see aidd_docs/memory/infra.md) — Terraform
# has no API for that step.

locals {
  ses_domains = ["myhobbees.fr", "myhobbees.pro"]
}

resource "aws_ses_domain_identity" "SendingDomain" {
  for_each = toset(local.ses_domains)
  domain   = each.value
}

resource "aws_ses_domain_dkim" "SendingDomain" {
  for_each = aws_ses_domain_identity.SendingDomain
  domain   = each.value.domain
}

output "ses_domain_verification_tokens" {
  description = "TXT record value for _amazonses.<domain> at OVH, per domain."
  value       = { for domain, identity in aws_ses_domain_identity.SendingDomain : domain => identity.verification_token }
}

output "ses_dkim_tokens" {
  description = "3 CNAME records per domain (<token>._domainkey.<domain> -> <token>.dkim.amazonses.com) to post at OVH."
  value       = { for domain, dkim in aws_ses_domain_dkim.SendingDomain : domain => dkim.dkim_tokens }
}

#######################################################
################# SES send permission ##################
#######################################################

# Narrow on purpose (see iam_staging_control.tf's own convention): scoped to
# exactly the 2 verified identity ARNs below, never ses:* or a wildcard
# resource. No separate SES API key — the Lambda's own role is enough, per
# GitHub #22.
resource "aws_iam_role_policy" "SesSend" {
  name = "${var.app}-${var.env}-ses-send"
  role = aws_iam_role.LambdaApi.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Action = [
        "ses:SendEmail",
      ]
      Resource = var.env == "stg" ? ["arn:aws:ses:${var.aws_app_region}:${data.aws_caller_identity.current.account_id}:identity/*"] : [for domain in local.ses_domains : aws_ses_domain_identity.SendingDomain[domain].arn]
    }]
  })
}
