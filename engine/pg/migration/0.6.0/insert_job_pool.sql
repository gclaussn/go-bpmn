INSERT INTO job_pool (
	partition,
	job_id,

	element_id,
	element_instance_id,
	process_id,
	process_instance_id,

	bpmn_element_id,
	bpmn_element_type,
	correlation_key,
	due_at,
	pooled_at,
	pooled_by,
	retry_count,
	type
)
SELECT
	partition,
	id AS job_id,

	element_id,
	element_instance_id,
	process_id,
	process_instance_id,

	bpmn_element_id,
	bpmn_element_type,
	correlation_key,
	due_at,
	created_at AS pooled_at,
	created_by AS pooled_by,
	retry_count,
	type
FROM
	job
WHERE
	completed_at IS NULL
ORDER BY
	due_at
;
