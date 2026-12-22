import React, { useState, useEffect } from "react";
import * as Popover from "@radix-ui/react-popover";
import UserProfileCard from "./UserProfileCard";
import { useUserProfile } from "../api/use-profile";

interface UserProfilePopoverProps {
  userId: string;
  children: React.ReactNode;
  side?: "top" | "right" | "bottom" | "left";
  align?: "start" | "center" | "end";
}

export default function UserProfilePopover({
  userId,
  children,
  side = "right",
  align = "start",
}: UserProfilePopoverProps) {
  const [isOpen, setIsOpen] = useState(false);
  const [isMobile, setIsMobile] = useState(false);

  useEffect(() => {
    const handleResize = () => {
      setIsMobile(window.innerWidth < 640);
    };
    handleResize();
    window.addEventListener("resize", handleResize);
    return () => window.removeEventListener("resize", handleResize);
  }, []);

  // Only fetch profile when popover is opened
  const { data: profile, isLoading } = useUserProfile(userId, isOpen);

  return (
    <Popover.Root open={isOpen} onOpenChange={setIsOpen}>
      <Popover.Trigger asChild>{children}</Popover.Trigger>

      <Popover.Portal>
        <Popover.Content
          side={isMobile ? "bottom" : side}
          align={isMobile ? "center" : align}
          sideOffset={8}
          className="z-[70] max-h-[var(--radix-popover-content-available-height)] overflow-y-auto rounded-xl outline-none shadow-lg"
          aria-label="User profile"
          collisionPadding={isMobile ? 16 : 10}
        >
          {isLoading || !profile ? (
            <UserProfileCard profile={null} isLoading={true} />
          ) : (
            <UserProfileCard profile={profile} onClose={() => setIsOpen(false)} />
          )}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  );
}
