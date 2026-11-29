UPDATE
	task
SET
	bpmn_element_type = b.bpmn_element_type
FROM
	task a
LEFT JOIN
	element b
ON
	b.id = a.element_id
WHERE
	task.element_id IS NOT NULL
;
