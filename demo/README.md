# HealthOps Demo Video

This directory contains the tools to record and produce the HealthOps demo video.

## How it works

1. **Playwright** records a browser session navigating through the app
2. **React Remotion** adds an animated intro, scene labels, and outro
3. Final MP4 is output to `out/healthops-demo.mp4`

## Prerequisites

- Node.js 18+
- ffmpeg (`brew install ffmpeg`)
- Docker Desktop
- HealthOps demo stack running on `http://localhost:18080`

## Re-record

```bash
# 1. Start the full demo stack from the repository root
cd ..
docker compose -f compose.demo.yaml up -d --build
scripts/demo-scenario.sh smoke

# 2. Record the raw browser video.
# The recorder logs in with admin / healthops-demo-admin by default and
# writes public/healthops-raw.webm for Remotion.
cd demo
node record-demo.mjs

# 3. Render the final edited video
npx remotion render src/index.ts HealthOpsDemo out/healthops-demo.mp4 --codec h264

# 4. Optional: copy to docs assets for release material
mkdir -p ../docs/assets
cp out/healthops-demo.mp4 ../docs/assets/
```

The same flow can be run from this directory with `npm run demo` after the
demo stack is healthy.

Environment overrides:

- `HEALTHOPS_DEMO_URL` or `HEALTHOPS_URL` changes the app URL.
- `HEALTHOPS_USERNAME` and `HEALTHOPS_PASSWORD` change login credentials.
- `HEADED=1` opens a visible browser while recording.
- `DEMO_RECORDING_MS=60000` controls the minimum raw recording length.
- `PLAYWRIGHT_CHROME_PATH` selects a local Chrome/Chromium executable.
- `FAIL_ON_CONSOLE_ERROR=1` makes recording fail when browser console errors are seen.

## Customizing

- Edit `record-demo.mjs` to change which pages are visited and timing
- Edit `src/HealthOpsDemo.tsx` to customize intro/outro cards, scene labels, and transitions
- Edit `src/Root.tsx` to change resolution or FPS
