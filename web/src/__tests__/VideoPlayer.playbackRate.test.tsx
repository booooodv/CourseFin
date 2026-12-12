import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import VideoPlayer, { PLAYBACK_RATE_STORAGE_KEY } from '../components/VideoPlayer';
import type { LessonPlaybackInfo } from '../types/coursefin';

function makePlayback(lessonId: string): LessonPlaybackInfo {
  return {
    lesson_id: lessonId,
    course_id: 'c1',
    media_file_id: 'mf1',
    play_session_id: `session-${lessonId}`,
    mode: 'direct',
    transcoding: false,
    stream_url: `/Videos/${lessonId}/stream.mp4`,
    subtitles: [],
    progress: { position_ticks: 0, played: false, play_count: 0 },
    video_codec: 'h264',
    audio_codec: 'aac',
    container: 'mp4',
    duration_ms: 120000,
  };
}

describe('VideoPlayer playback rate control', () => {
  beforeEach(() => {
    vi.stubGlobal('URL', class extends URL {
      static revokeObjectURL() {}
    });
    vi.spyOn(HTMLMediaElement.prototype, 'load').mockImplementation(() => {});
    vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => {});
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('changes the video playback rate from the bottom controls and keeps it when switching lessons', async () => {
    const user = userEvent.setup();
    localStorage.setItem(PLAYBACK_RATE_STORAGE_KEY, '1.25');
    const { container, rerender } = render(<VideoPlayer playback={makePlayback('l1')} />);

    const rateControl = screen.getByRole('combobox', { name: '播放倍速' });
    const video = container.querySelector('video')!;
    expect(rateControl.closest('.art-controls-right')).toBeInTheDocument();
    expect(rateControl).toHaveDisplayValue('1.25×');
    expect(video.playbackRate).toBe(1.25);

    await user.selectOptions(rateControl, '1.75');
    expect(rateControl).toHaveDisplayValue('1.75×');
    expect(video.playbackRate).toBe(1.75);
    expect(localStorage.getItem(PLAYBACK_RATE_STORAGE_KEY)).toBe('1.75');
    expect(rateControl).toHaveFocus();
    expect(fireEvent.keyDown(rateControl, { code: 'ArrowDown', key: 'ArrowDown' })).toBe(true);

    rerender(<VideoPlayer playback={makePlayback('l2')} />);
    const nextVideo = container.querySelector('video')!;
    fireEvent.loadedMetadata(nextVideo);

    expect(screen.getByRole('combobox', { name: '播放倍速' })).toHaveDisplayValue('1.75×');
    expect(nextVideo.playbackRate).toBe(1.75);
  });

  it('shows the actual rate even when it is outside the preset options', () => {
    localStorage.setItem(PLAYBACK_RATE_STORAGE_KEY, '0.5');
    const { container } = render(<VideoPlayer playback={makePlayback('l1')} />);

    const rateControl = screen.getByRole('combobox', { name: '播放倍速' });
    const video = container.querySelector('video')!;
    expect(rateControl).toHaveDisplayValue('0.5×');

    video.playbackRate = 2;
    fireEvent.rateChange(video);
    expect(rateControl).toHaveDisplayValue('2×');
  });
});
