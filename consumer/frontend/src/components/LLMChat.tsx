import React, { useState, useEffect, useRef } from "react";
import axios from "axios";
import {
  Container,
  SpaceBetween,
  Button,
  Box,
  Grid,
  PromptInput,
  Select,
  Input,
  FormField,
  Slider,
  Flashbar,
  ButtonGroup,
} from "@cloudscape-design/components";
import { theme } from "../theme/colors";

interface Message {
  id: string;
  text: string;
  isUser: boolean;
  timestamp: Date;
}

const LLMChat: React.FC = () => {
  const [messages, setMessages] = useState<Message[]>([]);
  const [inputValue, setInputValue] = useState("");
  const [isLoading, setIsLoading] = useState(false);
  const [models, setModels] = useState<any[]>([]);
  const [selectedModel, setSelectedModel] = useState<any>(null);
  const [temperature, setTemperature] = useState(1.0);
  const [showBackendWarning, setShowBackendWarning] = useState(false);
  const [isLoadingModels, setIsLoadingModels] = useState(true);
  const [errorMessage, setErrorMessage] = useState("");

  const handleTemperatureChange = (num: number) => {
    ;
    if (!isNaN(num)) {
      setTemperature(Math.max(0, Math.min(1, num)));
    } else {
      setTemperature(num);
    }
  };
  const [maxTokens, setMaxTokens] = useState("512");

  useEffect(() => {
    if (selectedModel) return;
    
    const fetchModels = () => {
      setIsLoadingModels(true);
      axios.get(`${window.location.protocol}//${window.location.hostname}:8080/models`, { timeout: 5000 })
        .then(res => {
          const modelOptions = res.data.data?.map((model: any) => ({
            label: model.id,
            value: model.id
          })) || [];
          setModels(modelOptions);
          if (modelOptions.length > 0) {
            setSelectedModel(modelOptions[0]);
            setShowBackendWarning(false);
          } else {
            setShowBackendWarning(true);
          }
        })
        .catch(err => {
          console.error("Failed to fetch models:", err);
          setShowBackendWarning(true);
        })
        .finally(() => setIsLoadingModels(false));
    };

    fetchModels();
    const interval = setInterval(fetchModels, 5000);
    return () => clearInterval(interval);
  }, [selectedModel]);

  const handleSendMessage = async () => {
    if (!inputValue.trim() || isLoading) return;

    const userMessage: Message = {
      id: Date.now().toString(),
      text: inputValue,
      isUser: true,
      timestamp: new Date(),
    };

    setMessages((prev) => [...prev, userMessage]);
    setInputValue("");
    setIsLoading(true);

    const botMessageId = (Date.now() + 1).toString();
    const botMessage: Message = {
      id: botMessageId,
      text: "",
      isUser: false,
      timestamp: new Date(),
    };
    setMessages((prev) => [...prev, botMessage]);

    try {
      const conversationMessages = [...messages, userMessage].map(msg => ({
        role: msg.isUser ? "user" : "assistant",
        content: msg.text
      }));
      console.log(conversationMessages)
      const response = await fetch(`${window.location.protocol}//${window.location.hostname}:8080/v1/chat/completions`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          model: selectedModel?.value || "default",
          messages: conversationMessages,
          stream: true,
          temperature: temperature,
          max_tokens: parseInt(maxTokens) || 512
        }),
      });

      if (response.status !== 200) {
        const errorBody = await response.text();
        let displayError = errorBody;
        try {
          const parsed = JSON.parse(errorBody);
          const innerError = JSON.parse(parsed.error);
          displayError = innerError.error?.message || errorBody;
        } catch (e) {
          // Use raw error if parsing fails
          console.log(e)
      
        }
        
        setErrorMessage(displayError);
       
        setIsLoading(false);
        return;
      }

      const reader = response.body?.getReader();
      const decoder = new TextDecoder();
      console.log(response)
      if (reader) {
        while (true) {
          const { done, value } = await reader.read();
          if (done) break;

          const chunk = decoder.decode(value);
          const lines = chunk.split("\n").filter(line => line.trim() !== "");
          console.log(chunk)
          for (const line of lines) {
            if (line.startsWith("data: ")) {
              const data = line.slice(6);
              if (data === "[DONE]") continue;
              
              try {
                const parsed = JSON.parse(data);
                const content = parsed.choices?.[0]?.delta?.content || "";
                if (content) {
                  console.log("Content is ",content)
                  setMessages((prev) =>
                    prev.map((msg) =>
                      msg.id === botMessageId ? { ...msg, text: msg.text + content } : msg
                    )
                  );
                }
              } catch (e) {
                // Skip invalid JSON
              }
            }
          }
        }
      }
    } catch (error) {
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === botMessageId ? { ...msg, text: "Error: Failed to get response" } : msg
        )
      );
      console.error("Error fetching response:", error);
    } finally {
      setIsLoading(false);
    }
  };

  const handleDeleteMessage = (messageId: string) => {
    setMessages((prev) => prev.filter((msg) => msg.id !== messageId));
  };

  const ChatBubble: React.FC<{ message: Message }> = ({ message }) => (
    <Box padding="s" margin={{ bottom: "s" }}>
      <Grid gridDefinition={[{ colspan: 1 }, { colspan: 11 }]}>
        <div
          style={{
            width: "32px",
            height: "32px",
            borderRadius: "50%",
            backgroundColor: message.isUser ? theme.colors.user.avatar : theme.colors.ai.avatar,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            color: theme.colors.text.primary,
            fontSize: "14px",
            fontWeight: "bold",
          }}
        >
          {message.isUser ? "U" : "AI"}
        </div>
        <Box padding={{ left: "s" }}>
          <div
            style={{
              backgroundColor: message.isUser ? theme.colors.user.bubble : theme.colors.ai.bubble,
              padding: "12px",
              borderRadius: "8px",
              maxWidth: "80%",
            }}
          >
            {message.text}
          </div>
          <Box
            fontSize="body-s"
            color="text-body-secondary"
            margin={{ top: "xs" }}
          >
            <Grid gridDefinition={[{ colspan: 10 }, { colspan: 2 }]}>
              <div>{message.timestamp.toLocaleTimeString()}</div>
              <ButtonGroup
              variant="icon"
                items={[
                  {
                    type: "icon-button",
                    id: "delete",
                    iconName: "remove",
                    text: "Delete",
                  },
                ]}
                onItemClick={() => handleDeleteMessage(message.id)}
              />
            </Grid>
          </Box>
        </Box>
      </Grid>
    </Box>
  );

  return (
    <Container>
      <Flashbar
        items={[
          ...(!selectedModel && isLoadingModels ? [{
            type: "info" as const,
            content: "Waiting for backend...",
            loading: true,
          }] : []),
          ...(!selectedModel && showBackendWarning ? [{
            type: "info" as const,
            content: "Unable to connect to backend, please wait until it is ready.",
            dismissible: true,
            loading: true,
            onDismiss: () => setShowBackendWarning(false),
          }] : []),
          ...(errorMessage ? [{
            type: "error" as const,
            content: errorMessage,
            dismissible: true,
            onDismiss: () => setErrorMessage(""),
          }] : []),
        ]}
      />
      <Grid gridDefinition={[{ colspan: 3 }, { colspan: 9 }]}>
        <SpaceBetween direction="vertical" size="m">
          <FormField label="Model">
            <Select
              selectedOption={selectedModel}
              onChange={({ detail }) => setSelectedModel(detail.selectedOption)}
              options={models}
              placeholder="Select a model"
              disabled={isLoading}
            />
          </FormField>
          <FormField label="Temperature">
            <Slider
              value={temperature}
              onChange={({ detail }) => handleTemperatureChange(detail.value)}
              min={0}
              max={1}
              step={0.1}
              disabled={isLoading}
            />
          </FormField>
          <FormField label="Max Tokens">
            <Input
              value={maxTokens}
              onChange={({ detail }) => setMaxTokens(detail.value)}
              type="number"
              disabled={isLoading}
            />
          </FormField>
        </SpaceBetween>
        <SpaceBetween direction="vertical" size="l">
          <div
            style={{
              height: "400px",
              overflowY: "auto",
              border: `1px solid ${theme.colors.border}`,
              borderRadius: "8px",
              padding: "16px",
            }}
          >
            {messages.length === 0 ? (
              <Box textAlign="center" color="text-body-secondary">
                Start a conversation with the LLM
              </Box>
            ) : (
              messages.map((message) => (
                <ChatBubble key={message.id} message={message} />
              ))
            )}
          </div>
          <Grid gridDefinition={[{ colspan: 10 }, { colspan: 2 }]}>
            <PromptInput
              value={inputValue}
              onChange={({ detail }) => setInputValue(detail.value)}
              placeholder="Ask a question..."
              onKeyDown={(e) => e.detail.key === "Enter" && handleSendMessage()}
              disabled={!selectedModel || isLoading}
            />
            <Button variant="primary" onClick={handleSendMessage} disabled={!selectedModel || isLoading}>
              {isLoading ? "Sending..." : "Send"}
            </Button>
          </Grid>
        </SpaceBetween>
      </Grid>
    </Container>
  );
};

export default LLMChat;
