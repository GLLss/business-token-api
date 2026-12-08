import { vi } from 'vitest';

type CanvasContext = Partial<CanvasRenderingContext2D>;

HTMLCanvasElement.prototype.getContext = vi.fn((contextId: string) => {
  if (contextId !== '2d') return null;
  const context: CanvasContext = {
    fillStyle: 'rgba(0, 0, 0, 0)',
    fillRect: () => undefined,
    clearRect: () => undefined,
    getImageData: () => ({ data: new Uint8ClampedArray(4) }) as ImageData,
    putImageData: () => undefined,
    createImageData: () => ({ data: new Uint8ClampedArray(4) }) as ImageData,
    setTransform: () => undefined,
    drawImage: () => undefined,
    save: () => undefined,
    fillText: () => undefined,
    restore: () => undefined,
    beginPath: () => undefined,
    moveTo: () => undefined,
    lineTo: () => undefined,
    stroke: () => undefined,
    closePath: () => undefined,
    arc: () => undefined,
    measureText: () => ({ width: 0 }) as TextMetrics,
    transform: () => undefined,
    rect: () => undefined,
    clip: () => undefined,
  };
  return context as CanvasRenderingContext2D;
}) as unknown as HTMLCanvasElement['getContext'];
