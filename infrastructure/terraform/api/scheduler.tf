#######################################################
################# Scheduled jobs ######################
#######################################################

locals {
  jobs_enabled     = nonsensitive(var.jobs_secret != "")
  reminder_minutes = [0, 15, 30]
}

resource "aws_iam_role" "SchedulerProgressReminders" {
  count = local.jobs_enabled ? 1 : 0

  name = "${var.app}-${var.env}-scheduler-progress-reminders"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "scheduler.amazonaws.com" }
    }]
  })
}

resource "aws_iam_role_policy" "SchedulerProgressReminders" {
  count = local.jobs_enabled ? 1 : 0

  name = "invoke-api-lambda"
  role = aws_iam_role.SchedulerProgressReminders[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect   = "Allow"
      Action   = "lambda:InvokeFunction"
      Resource = aws_lambda_function.Api.arn
    }]
  })
}

resource "aws_scheduler_schedule" "ProgressReminders" {
  count = local.jobs_enabled ? length(local.reminder_minutes) : 0

  name                         = "${var.app}-${var.env}-progress-reminders-${local.reminder_minutes[count.index]}"
  schedule_expression          = "cron(${local.reminder_minutes[count.index]} 18 * * ? *)"
  schedule_expression_timezone = "Europe/Paris"

  flexible_time_window {
    mode = "OFF"
  }

  target {
    arn      = aws_lambda_function.Api.arn
    role_arn = aws_iam_role.SchedulerProgressReminders[0].arn

    input = jsonencode({
      version        = "2.0"
      routeKey       = "POST /v1/internal/jobs/progress-reminders"
      rawPath        = "/v1/internal/jobs/progress-reminders"
      rawQueryString = ""
      headers        = { "x-jobs-secret" = var.jobs_secret }
      requestContext = {
        domainName = "scheduler.internal"
        http = {
          method   = "POST"
          path     = "/v1/internal/jobs/progress-reminders"
          protocol = "HTTP/1.1"
          sourceIp = "127.0.0.1"
        }
      }
      isBase64Encoded = false
    })

    retry_policy {
      maximum_retry_attempts       = 2
      maximum_event_age_in_seconds = 3600
    }
  }
}
