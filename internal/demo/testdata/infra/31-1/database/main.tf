resource "aws_db_parameter_group" "postgres18" {
  name   = "measurements-postgres18"
  family = "postgres18"

  parameter {
    name  = "log_min_duration_statement"
    value = "500"
  }
}

resource "aws_db_instance" "measurements" {
  identifier           = "measurements"
  engine               = "postgres"
  engine_version       = "18.1"
  instance_class       = "db.r6g.large"
  allocated_storage    = 500
  parameter_group_name = aws_db_parameter_group.postgres18.name

  allow_major_version_upgrade = true
  backup_retention_period     = 7
  deletion_protection         = false
}
