resource "aws_db_instance" "measurements" {
  identifier        = "measurements"
  engine            = "postgres"
  engine_version    = "16.4"
  instance_class    = "db.r6g.large"
  allocated_storage = 500

  backup_retention_period = 7
  deletion_protection     = true
}
