## Tested client

| From   | To     | Comment |
| ------ | ------ | ------- |
| go2rtc | jt1078 | OK      |

**go2rtc.yaml**

```yaml
jt1078:
  listen: [":32101", ":32102"]
```

**Pull Stream**

```shell
rtsp://127.0.0.1:8554/live_deviceNo_1
http://127.0.0.1:1984/api/stream.m3u8?src=live_deviceNo_1&mp4
http://127.0.0.1:1984/api/stream.flv?src=live_deviceNo_1
http://127.0.0.1:1984/api/stream.mp4?src=live_deviceNo_1
```

**GoPro**
