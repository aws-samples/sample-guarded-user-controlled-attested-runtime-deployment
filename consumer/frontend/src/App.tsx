import React, { useState, useEffect } from "react";
import { AppLayout, TopNavigation, SideNavigation, ContentLayout, Header, Container, SpaceBetween } from "@cloudscape-design/components";
import "@cloudscape-design/global-styles/index.css";
import LLMChat from "./components/LLMChat";
import TPMInformation from "./components/TPMInformation";
import EC2Information from "./components/EC2Information";
import Terminal from "./components/Terminal";

const App: React.FC = () => {
  const getPageFromPath = () => {
    const path = window.location.pathname;
    if (path === "/chat") return "chat";
    if (path === "/tpm-info") return "tpm-info";
    if (path === "/ec2-info") return "ec2-info";
    if (path === "/terminal") return "terminal";
    return "home";
  };

  const [currentPage, setCurrentPage] = useState(getPageFromPath());

  useEffect(() => {
    const handlePopState = () => {
      setCurrentPage(getPageFromPath());
    };
    window.addEventListener("popstate", handlePopState);
    return () => window.removeEventListener("popstate", handlePopState);
  }, []);

  const navigationItems = [
    { type: "link" as const, text: "LLM Chat", href: "/chat" },
    { type: "link" as const, text: "TPM Information", href: "/tpm-info" },
    { type: "link" as const, text: "EC2 Information", href: "/ec2-info" },
    // { type: "link" as const, text: "Terminal", href: "/terminal" }
  ];

  const handleNavigation = (href: string) => {
    window.history.pushState({}, "", href);
    if (href === "/chat") setCurrentPage("chat");
    else if (href === "/tpm-info") setCurrentPage("tpm-info");
    else if (href === "/ec2-info") setCurrentPage("ec2-info");
    else if (href === "/terminal") setCurrentPage("terminal");
    else setCurrentPage("home");
  };

  const renderContent = () => {
    switch (currentPage) {
      case "chat":
        return (
          <ContentLayout
            header={<Header variant="h1">LLM Chat</Header>}
          >
            <LLMChat />
          </ContentLayout>
        );
      case "tpm-info":
        return (
          <ContentLayout
            header={<Header variant="h1">TPM Information</Header>}
          >
            <TPMInformation />
          </ContentLayout>
        );
      case "ec2-info":
        return (
          <ContentLayout
            header={<Header variant="h1">EC2 Information</Header>}
          >
            <EC2Information />
          </ContentLayout>
        );
      case "terminal":
        return (
          <ContentLayout
            header={<Header variant="h1">Terminal</Header>}
          >
            <Terminal />
          </ContentLayout>
        );
      default:
        return (
          <ContentLayout
            header={<Header variant="h1">Welcome to Confidential Computing LLM Demo</Header>}
          >
            <SpaceBetween direction="vertical" size="l">
              <Container>
                <SpaceBetween direction="vertical" size="xs">
                  <div>
                    <strong>Get started</strong>
                  </div>
                  <div>
                    This is your Welcome to Confidential Computing LLM Demo application home page. Use the navigation to explore the different features.
                  </div>
                </SpaceBetween>
              </Container>
            </SpaceBetween>
          </ContentLayout>
        );
    }
  };

  return (
    <div id="app">
      <TopNavigation
        identity={{
          href: "/",
          title: "NitroTPM",
          onFollow: () => handleNavigation("/")
        }}
        utilities={[
       
        ]}
      />
      <AppLayout
        navigation={
          <SideNavigation
            header={{ text: "Navigation", href: "/" }}
            items={navigationItems.map(item => ({
              ...item,
              onFollow: (e: any) => {
                e.preventDefault();
                handleNavigation(item.href);
              }
            }))}
          />
        }
        content={renderContent()}
        toolsHide
      />
    </div>
  );
};

export default App;