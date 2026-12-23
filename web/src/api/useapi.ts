import { useQueryClient } from "@tanstack/react-query";
import { apiOf, type Api } from "./client";

/** The routes of the server this part of the page is of (server.tsx ServerScope): this Iridium's,
 *  but in a linked one's settings, that one's. */
export const useApi = (): Api => apiOf(useQueryClient());
