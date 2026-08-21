import asyncio
import websockets
import json

async def connect_ais():
    async with websockets.connect("wss://stream.aisstream.io/v0/stream") as websocket:
        subscribe_message = {
            "APIKey": "5c225e250f9ee5c8b29c9d395d0482f176165db2",
            "BoundingBoxes": [[[-90, -180], [90, 180]]],
            "FiltersShipMMSI": ["311000877"]
        }
        await websocket.send(json.dumps(subscribe_message))
        
        while True:
            try:
                message = await asyncio.wait_for(websocket.recv(), timeout=10.0)
                print("Received:", message)
            except asyncio.TimeoutError:
                print("Timeout waiting for message")
                break

asyncio.run(connect_ais())
