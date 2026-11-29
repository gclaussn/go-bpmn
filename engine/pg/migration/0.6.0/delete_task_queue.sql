DELETE FROM
	task_queue
USING
	task
WHERE
	task.partition = task_queue.partition AND
	task.id = task_queue.task_id AND
	task.state = 'LOCKED'
;
