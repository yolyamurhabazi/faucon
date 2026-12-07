#!/usr/bin/env python3
"""Loopback-only TCP bridge used by the native Windows API.

WSL localhost forwarding does not consistently publish services started by
systemd on every Windows/WSL build.  This small foreground process gives WSL a
normal user-space listener, which Windows forwards reliably, while PostgreSQL
and Redis remain private inside WSL.
"""

from __future__ import annotations

import argparse
import asyncio
import contextlib
import signal


async def copy_stream(reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
    try:
        while chunk := await reader.read(64 * 1024):
            writer.write(chunk)
            await writer.drain()
    finally:
        with contextlib.suppress(Exception):
            writer.write_eof()


async def handle_client(
    client_reader: asyncio.StreamReader,
    client_writer: asyncio.StreamWriter,
    target_host: str,
    target_port: int,
) -> None:
    target_writer: asyncio.StreamWriter | None = None
    try:
        target_reader, target_writer = await asyncio.open_connection(target_host, target_port)
        upstream = asyncio.create_task(copy_stream(client_reader, target_writer))
        downstream = asyncio.create_task(copy_stream(target_reader, client_writer))
        done, pending = await asyncio.wait({upstream, downstream}, return_when=asyncio.FIRST_COMPLETED)
        for task in pending:
            task.cancel()
        await asyncio.gather(*done, *pending, return_exceptions=True)
    except (ConnectionError, OSError):
        pass
    finally:
        client_writer.close()
        with contextlib.suppress(Exception):
            await client_writer.wait_closed()
        if target_writer is not None:
            target_writer.close()
            with contextlib.suppress(Exception):
                await target_writer.wait_closed()


async def run(args: argparse.Namespace) -> None:
    server = await asyncio.start_server(
        lambda reader, writer: handle_client(reader, writer, args.target_host, args.target_port),
        args.listen_host,
        args.listen_port,
        reuse_address=True,
    )
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for event in (signal.SIGINT, signal.SIGTERM):
        with contextlib.suppress(NotImplementedError):
            loop.add_signal_handler(event, stop.set)
    async with server:
        print(
            f"bridge ready {args.listen_host}:{args.listen_port} -> "
            f"{args.target_host}:{args.target_port}",
            flush=True,
        )
        await stop.wait()


def parse_arguments() -> argparse.Namespace:
    parser = argparse.ArgumentParser()
    parser.add_argument("--listen-host", default="127.0.0.1")
    parser.add_argument("--listen-port", type=int, required=True)
    parser.add_argument("--target-host", default="127.0.0.1")
    parser.add_argument("--target-port", type=int, required=True)
    values = parser.parse_args()
    for port in (values.listen_port, values.target_port):
        if port < 1 or port > 65535:
            parser.error("ports must be between 1 and 65535")
    return values


if __name__ == "__main__":
    asyncio.run(run(parse_arguments()))
