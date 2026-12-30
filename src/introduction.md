---
description: What is go-bpmn?
outline: deep
---

<script setup>
import Image from './components/Image.vue'
</script>

# Introduction

go-bpmn is a process engine for executing and automating processes, modeled using the [Business Process Model and Notation](https://www.omg.org/spec/BPMN/2.0/) (BPMN 2.0) standard.

## Design principals

The following principals explain why go-bpmn was built and how it is working.

### No BPMN extension

The execution of a process does not rely on BPMN extension elements - a mechanism to extend standard BPMN elements with additional, software-specific properties.
As a result, processes can be modeled, using any modeler that produces valid BPMN 2.0 XML.

### Job delegation

When an execution reaches a BPMN element that requires process-specific logic (e.g. an exclusive gateway or a service task), the process engine delegates the work in form of a job.
A job is a unit of work, which must be locked, executed and completed by a worker - a system, application or user that automates a process.

Due to this design, process automation is completely independent of process modelling.
Moreover job delegation allows to execute any logic in any language, and to scale workers without affecting the process engine.

### PostgreSQL based

[PostgreSQL](https://www.postgresql.org/about/) is one of the most popular database management systems.
It is well understood and known for its reliability, performance and good documentation.

The process engine stores processes, execution state and data in a PostgreSQL database.
It makes use of choosen SQL features and concepts like table partitioning, row-level locking, skip locking, conflict actions or information duplication.
This ensures that information can be looked up efficiently, joins are avoided, and concurrent execution is guaranteed.

## Architecture

go-bpmn consists of

- Process engine
- Persistence layer (PostgreSQL or in-memory for testing) to store processes, execution state and data
- Worker SDK to implement and automate processes
- Client to interact with an engine via HTTP
- Server, providing an engine's API via HTTP
- Daemon to run a process engine and server as a background process

### Go Embedded engine

In this scenario, a process engine is embedded in a Go application.
The application is responsible for configuration, instantiation and shutdown of the engine.

To interact with the process engine, the application calls the engine's Go API.
For process automation, the worker SDK can be utilized.

<Image src="go-embedded-engine.png" alt="Go embedded engine" />

### Go Remote engine

In this scenario, a process engine is integrated in a Go application via HTTP.
A HTTP client is needed to communicate with a remote engine, running in a daemon.
The application is responsible for configuration, instantiation and shutdown of the HTTP client.

To interact with the process engine, the application calls the engine's Go API, using the HTTP client.
For process automation, the worker SDK can be utilized.

<Image src="go-remote-engine.png" alt="Go remote engine" />

### Remote engine

In this scenario, a process engine is integrated in any application via HTTP.
The HTTP client can be generated using the [OpenAPI specification](api-documentation#http-api).

<Image src="remote-engine.png" alt="remote engine" />
