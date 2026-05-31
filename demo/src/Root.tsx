import { Composition } from "remotion";
import { HealthOpsDemo } from "./HealthOpsDemo";

const FPS = 30;
// Intro: 4s, recording: 63s, outro: 4s = 71s total.
const DURATION_SECONDS = 71;

export const RemotionRoot: React.FC = () => {
  return (
    <Composition
      id="HealthOpsDemo"
      component={HealthOpsDemo}
      durationInFrames={DURATION_SECONDS * FPS}
      fps={FPS}
      width={1440}
      height={900}
    />
  );
};
