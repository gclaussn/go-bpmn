INSERT INTO task_queue (
	partition,
	task_id,

	element_id,
	element_instance_id,
	process_id,
	process_instance_id,

	bpmn_element_id,
	bpmn_element_type,
	due_at,
	queued_at,
	queued_by,
	retry_count,
	serialized_task,
	type
)
SELECT
	partition,
	id AS task_id,

	element_id,
	element_instance_id,
	process_id,
	process_instance_id,

	bpmn_element_id,
	bpmn_element_type,
	due_at,
	created_at AS queued_at,
	created_by AS queued_by,
	retry_count,
	serialized_task,
	type
FROM
	task
WHERE
	completed_at IS NULL
ORDER BY
	due_at
;
