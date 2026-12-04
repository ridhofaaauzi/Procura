import { Navbar } from "@/components/Navbar";
import { FaqAndFooterSection } from "@/components/sections/FaqAndFooterSection";
import { HeroSection } from "@/components/sections/HeroSection";
import { PricingSection } from "@/components/sections/PricingSection";
import { RolesAndSecuritySection } from "@/components/sections/RolesAndSecuritySection";
import { WorkflowAndFeaturesSection } from "@/components/sections/WorkflowAndFeaturesSection";

export default function LandingPage() {
  return (
    <div className="min-h-screen bg-background text-foreground">
      <Navbar />
      <main>
        <HeroSection />
        <WorkflowAndFeaturesSection />
        <RolesAndSecuritySection />
        <PricingSection />
        <FaqAndFooterSection />
      </main>
    </div>
  );
}
