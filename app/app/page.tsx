import Header from "@/components/site/Header";
import Hero from "@/components/hero/Hero";
import Footer from "@/components/site/Footer";
import WhyEden from "@/components/sections/WhyEden";
import HowItWorks from "@/components/sections/HowItWorks";
import FieldGuide from "@/components/sections/FieldGuide";
import Tracked from "@/components/sections/Tracked";
import GitInspired from "@/components/sections/GitInspired";
import UseCases from "@/components/sections/UseCases";
import CliSection from "@/components/sections/CliSection";
import AgentSkillSection from "@/components/sections/AgentSkillSection";
import InstallSection from "@/components/sections/InstallSection";

export default function Home() {
  return (
    <>
      <Header />
      <main className="min-h-screen bg-night">
        <Hero />
        <WhyEden />
        <HowItWorks />
        <FieldGuide />
        <Tracked />
        <GitInspired />
        <UseCases />
        <CliSection />
        <AgentSkillSection />
        <InstallSection />
        <Footer />
      </main>
    </>
  );
}
