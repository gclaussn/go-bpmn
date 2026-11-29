INSERT INTO task_queue_lock
SELECT
	task_queue.id,

	task_queue.partition,
	task_queue.task_id,

	task_queue.element_id,
	task_queue.element_instance_id,
	task_queue.process_id,
	task_queue.process_instance_id,

	task_queue.bpmn_element_id,
	task_queue.bpmn_element_type,
	task_queue.due_at,
	task.locked_at,
	task.locked_by,
	task_queue.retry_count,
	task_queue.serialized_task,
	task_queue.type
FROM
	task_queue
INNER JOIN
	task
ON
	task.partition = task_queue.partition AND
	task.id = task_queue.task_id AND
	task.state = 'LOCKED'
ORDER BY
	task_queue.due_at
;
