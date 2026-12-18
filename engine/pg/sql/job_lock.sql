SELECT
	job_pool.id,

	job_pool.partition,
	job_pool.job_id,

	job_pool.element_id,
	job_pool.element_instance_id,
	job_pool.process_id,
	job_pool.process_instance_id,

	job_pool.bpmn_element_id,
	job_pool.bpmn_element_type,
	job_pool.correlation_key,
	job_pool.due_at,
	job_pool.retry_count,
	job_pool.type,

	element_instance.state
FROM
	job_pool
LEFT JOIN
	element_instance
ON
	element_instance.partition = job_pool.partition AND
	element_instance.id = job_pool.element_instance_id
WHERE
  job_pool.process_id IN ({{.ProcessIds | joinInt32}}) AND
	job_pool.due_at <= $1
{{if not .Partition.IsZero}}
	AND job_pool.partition = '{{.Partition}}'
{{end}}
{{if ne .Id 0}}
	AND job_pool.job_id = {{.Id}}
{{end}}

{{if ne .ProcessInstanceId 0}}
	AND job_pool.process_instance_id = {{.ProcessInstanceId}}
{{end}}
ORDER BY
	job_pool.due_at
LIMIT
	{{.Limit}}
FOR UPDATE OF job_pool SKIP LOCKED
