import { SentinezLogo } from '@sentinez/ui/core/sentinez-logo';

export default function NotFound() {
  return (
    <div className="flex flex-col gap-2 items-center justify-center h-screen">
      <div className="flex flex-col gap-5">
        <div className="flex gap-2 items-center">
          <SentinezLogo size={150} />
          <div className=" flex flex-col gap-2">
            <div className="font-medium text-7xl font-mono mx-2">404</div>
            <div className="font-medium text-2xl font-mono mx-2">Not Found!</div>
          </div>
        </div>
      </div>
    </div>
  );
}
