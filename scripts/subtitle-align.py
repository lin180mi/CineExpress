"""Align existing subtitles to sampled dialogue using Silero VAD."""

import json
import signal
import subprocess
import sys
from pathlib import Path

import numpy as np
import onnxruntime as ort
import pysubs2
from charset_normalizer import from_bytes

RATE = 16000
FRAME = 512
FRAME_MS = FRAME * 1000 // RATE
HALF_WINDOW = 23000 // FRAME_MS
MAX_SHIFT = 30000 // FRAME_MS
MODEL = Path(__file__).with_name("silero.onnx")


class AlignmentError(Exception):
    pass


def load_subtitles(path):
    data = path.read_bytes()
    try:
        text = data.decode("utf-8-sig")
    except UnicodeDecodeError:
        detected = from_bytes(data).best()
        if detected is None:
            raise AlignmentError("无法识别字幕编码，请先转换为 UTF-8") from None
        text = str(detected)
    return pysubs2.SSAFile.from_string(text, format_=path.suffix[1:])


def read_audio(url, start_frame, end_frame):
    command = [
        "ffmpeg", "-nostdin", "-v", "error",
        "-protocol_whitelist", "http,https,tcp,tls",
        "-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,avi,mpegts,mpeg,wav,flac,mp3,ogg,asf,flv",
        "-rw_timeout", "12000000", "-threads", "1",
        "-ss", str(start_frame * FRAME_MS / 1000), "-i", url,
        "-map", "0:a:0", "-vn", "-sn", "-dn",
        "-t", str((end_frame - start_frame) * FRAME_MS / 1000),
        "-ac", "1", "-ar", str(RATE), "-c:a", "pcm_s16le",
        "-f", "s16le", "pipe:1",
    ]
    try:
        audio = subprocess.run(command, capture_output=True, timeout=90, check=True).stdout
    except (subprocess.TimeoutExpired, subprocess.CalledProcessError):
        raise AlignmentError("读取影片音频失败或超时，请确认 STRM 可以播放") from None
    return np.frombuffer(audio, dtype="<i2").astype(np.float32) / 32768


def speech_probabilities(model, audio):
    context = np.zeros((1, 64), dtype=np.float32)
    state = np.zeros((2, 1, 128), dtype=np.float32)
    rate = np.array(RATE, dtype=np.int64)
    blocks = audio[: len(audio) // FRAME * FRAME].reshape(-1, FRAME)
    probabilities = np.empty(len(blocks))
    for index, block in enumerate(blocks):
        frames = np.concatenate((context, block[None, :]), axis=1)
        prob, state = model.run(None, {"input": frames, "state": state, "sr": rate})
        probabilities[index] = prob.item()
        context = frames[:, -64:]
    return probabilities


def sample_scores(url, model, cues, center):
    first = max(0, center - HALF_WINDOW)
    last = min(center + HALF_WINDOW, max(end for _, end in cues))
    if last - first < 12000 // FRAME_MS:
        return None
    text = np.zeros(last - first)
    for start, end in cues:
        if start < last and end > first:
            text[max(0, start - first) : min(last, end) - first] = 1
    text -= text.mean()
    text_norm = np.linalg.norm(text)
    if text_norm < 3:
        return None

    audio_start = max(0, first - MAX_SHIFT)
    speech = speech_probabilities(model, read_audio(url, audio_start, last + MAX_SHIFT))
    if len(speech) < len(text) or np.count_nonzero(speech > 0.5) < 1000 // FRAME_MS:
        return None

    # Pearson correlation for every subtitle shift in the sampled audio.
    sums = np.cumsum(np.r_[0.0, speech])
    squares = np.cumsum(np.r_[0.0, speech**2])
    n = len(text)
    variance = squares[n:] - squares[:-n] - (sums[n:] - sums[:-n]) ** 2 / n
    denom = text_norm * np.sqrt(np.maximum(variance, 0))
    scores = np.full(2 * MAX_SHIFT + 1, np.nan)
    shifts = np.arange(len(denom)) + audio_start - first
    valid = (np.abs(shifts) <= MAX_SHIFT) & (denom > 1e-6)
    scores[shifts[valid] + MAX_SHIFT] = np.correlate(speech, text, mode="valid")[valid] / denom[valid]
    return scores


def align(url, subtitles):
    cues = sorted(
        (entry.start // FRAME_MS, -(-entry.end // FRAME_MS))
        for entry in subtitles.events
        if entry.is_text and entry.plaintext.strip() and entry.end > entry.start
    )
    if len(cues) < 8:
        raise AlignmentError("可参考的字幕对白太少，无法可靠调轴")

    options = ort.SessionOptions()
    options.intra_op_num_threads = options.inter_op_num_threads = 1
    model = ort.InferenceSession(str(MODEL), sess_options=options, providers=["CPUExecutionProvider"])
    centers = []
    samples = []
    for quantile in (0.5, 0.15, 0.85):
        center = cues[round((len(cues) - 1) * quantile)][0]
        if all(abs(center - other) >= 2 * HALF_WINDOW for other in centers):
            scores = sample_scores(url, model, cues, center)
            if scores is not None:
                centers.append(center)
                samples.append(scores)
    if not samples:
        raise AlignmentError("采样中没有足够的可匹配对白")

    counts = np.sum(np.isfinite(samples), axis=0)
    average = np.full(counts.shape, -np.inf)
    np.divide(np.nansum(samples, axis=0), counts, out=average, where=counts > len(samples) // 2)
    best = int(np.argmax(average))
    peak = average[best]
    other_peaks = average[np.abs(np.arange(len(average)) - best) >= 1300 // FRAME_MS]
    if peak < 0.29 or peak - other_peaks.max(initial=-np.inf) < 0.035:
        raise AlignmentError("对白与字幕的匹配度不足，无法可靠调轴")
    return (best - MAX_SHIFT) * FRAME_MS


def main(url, source, destination):
    subtitles = load_subtitles(Path(source))
    offset_ms = align(url, subtitles)
    if abs(offset_ms) >= 96:
        subtitles.shift(ms=offset_ms)
        subtitles.events = [entry for entry in subtitles.events if entry.end > 0]
        for entry in subtitles.events:
            entry.start = max(entry.start, 0)
        subtitles.save(destination, format_=Path(source).suffix[1:])
    return {"offset_ms": offset_ms}


def terminate(_signum, _frame):
    # Unwind subprocess.run so its FFmpeg child is reaped on cancellation.
    raise SystemExit(1)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, terminate)
    try:
        result = main(*sys.argv[1:])
    except AlignmentError as error:
        result = {"error": str(error)}
    except (OSError, ValueError, pysubs2.Pysubs2Error):
        result = {"error": "字幕读取或格式解析失败"}
    print(json.dumps(result))
